package main

import (
	"bytes"
	"compress/gzip"
	"crypto/sha256"
	"encoding/binary"
	"encoding/csv"
	"encoding/hex"
	"encoding/json/v2"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strconv"

	c "symbios/generated/go/contracts"
	"symbios/internal/runtime"
	"symbios/internal/world"
)

type workshopWindow struct {
	tick                            c.Tick
	cursor                          c.EventCursor
	hash, events, checkpoint, audit c.LabDigest
}

// tripAudit is one case's independent audit. The workshop audit keeps the
// shared ledger of actions, payments and budgets; a case may add its own
// proof on top and checkpoint both.
type tripAudit interface {
	visit(*world.State, []c.WorldEvent) error
	boundary(*world.State, [32]byte) (workshopWindow, []byte, error)
	inventory(*world.State) error
	verdicts() []workshopVerdict
	finish() error
	ledger() *workshopLedger
}

// newAudit starts a cold audit that writes its tables to out.
func (r *workshopRun) newAudit(out *workshopEvidence) (tripAudit, error) {
	base := &workshopAudit{run: r, out: out}
	base.headers()
	if r.trip == "home" {
		return newHomeAudit(base)
	}
	return base, nil
}

// restoreAudit resumes the audit from a checkpoint's ledger bytes.
func (r *workshopRun) restoreAudit(raw []byte) (tripAudit, error) {
	base := &workshopAudit{run: r}
	if r.trip == "home" {
		return restoreHomeAudit(base, raw)
	}
	if err := json.Unmarshal(raw, &base.workshopLedger, json.RejectUnknownMembers(true)); err != nil {
		return nil, err
	}
	return base, nil
}

func (r *workshopRun) run(record bool, log io.Writer) (a tripAudit, err error) {
	return r.runWith(record, log, runtime.RunLabWithInputs)
}

func (r *workshopRun) runWith(record bool, log io.Writer, execute labExecutor) (a tripAudit, err error) {
	var e workshopEvidence
	defer func() { err = errors.Join(err, e.close()) }()
	if err = e.open(r.dir, record); err != nil {
		return nil, err
	}
	in := r.in
	for _, cmd := range in.Commands {
		if err = e.contract("commands", cmd); err != nil {
			return nil, err
		}
	}
	in.Checkpoints = make(map[c.Tick]*runtime.LabCheckpoint, len(r.ticks))
	for _, t := range r.ticks {
		in.Checkpoints[t] = new(runtime.LabCheckpoint)
	}
	a, err = r.newAudit(&e)
	if err != nil {
		return nil, err
	}
	e.csv("windows", "tick", "cursor", "hash", "events", "checkpoint", "audit", "input", "run")
	suffix := sha256.New()
	whole := sha256.New()
	index := 0
	schedule, err := execute(r.data, r.end, vegetationNow, in, func(s *world.State, events []c.WorldEvent) error {
		for _, event := range events {
			if err := e.contract("events", event); err != nil {
				return err
			}
			if err := digestEvent(suffix, event); err != nil {
				return err
			}
			if err := digestEvent(whole, event); err != nil {
				return err
			}
		}
		if err := a.visit(s, events); err != nil {
			return fmt.Errorf("%s at %d, command %d: %w", r.trip, s.Tick, a.ledger().Next+1, err)
		}
		if cp := in.Checkpoints[s.Tick]; cp != nil {
			w, raw, err := a.boundary(s, cp.Digest)
			if err != nil {
				return err
			}
			w.events = c.LabDigest(hex.EncodeToString(suffix.Sum(nil)))
			suffix.Reset()
			e.csv("windows", w.tick, w.cursor, w.hash, w.events, w.checkpoint, w.audit, r.input, in.RunDigest)
			if record {
				if err := writeWorkshopCheckpoint(r.dir, s.Tick, cp, raw); err != nil {
					return err
				}
			} else if w != r.windows[index] {
				return fmt.Errorf("cold replay mismatch at %d", s.Tick)
			}
			delete(in.Checkpoints, s.Tick)
			index++
			if _, err := fmt.Fprintf(log, "tick=%d window=%d cursor=%d commands=%d\n", s.Tick, index-1, w.cursor, a.ledger().Next); err != nil {
				return err
			}
		}
		return e.err
	})
	if err != nil {
		return nil, err
	}
	l := a.ledger()
	if index != len(r.ticks) || l.Next != len(in.Commands) || !slices.Equal(schedule, r.schedule) {
		return nil, fmt.Errorf("incomplete %s replay", r.trip)
	}
	e.csv("trial", "protocol", "checkpoint", "seed", "bundle", "schedule", "input", "run", "end", "cursor", "events", "stock", "peakBeforeBag", "peak", "drawnMl", "irrigatedMl", "consumedMl")
	e.csv("trial", r.data.Manifest.ProtocolVersion, world.CheckpointVersion, workshopSeed, r.data.Bundle.ID(), schedule, r.input, in.RunDigest, r.end, l.Cursor, hex.EncodeToString(whole.Sum(nil)), l.Stock, l.PeakBefore, l.Peak, l.Drawn, l.Irrigated, l.Consumed)
	e.csv("chains", "chain", "requirement", "observed")
	for i, verdict := range a.verdicts() {
		e.csv("chains", i+1, verdict.name, verdict.ok)
	}
	if err = e.close(); err != nil {
		return nil, err
	}
	if record {
		err = writeEvidence(filepath.Join(r.dir, "SHA256SUMS"), e.manifest())
	} else {
		err = checkWorkshopFiles(r.dir, &e)
	}
	return a, err
}

func (a *workshopAudit) ledger() *workshopLedger { return &a.workshopLedger }

func (a *workshopAudit) boundary(s *world.State, binding [32]byte) (workshopWindow, []byte, error) {
	return a.window(s, binding, a.workshopLedger)
}

// The audit snapshot is a private cache, bound to the runtime's exact
// checkpoint and complete input identity. Never use it for the cold audit.
func (a *workshopAudit) window(s *world.State, binding [32]byte, ledger any) (workshopWindow, []byte, error) {
	var w workshopWindow
	if s.DurableCursor() != a.Cursor {
		return w, nil, errors.New("workshop cursor mismatch")
	}
	if err := a.inventory(s); err != nil {
		return w, nil, err
	}
	if err := a.budget(s); err != nil {
		return w, nil, err
	}
	h, err := s.Hash()
	if err != nil {
		return w, nil, err
	}
	raw, err := json.Marshal(ledger, json.Deterministic(true))
	if err != nil {
		return w, nil, err
	}
	w = workshopWindow{tick: s.Tick, cursor: a.Cursor, hash: c.LabDigest(h), checkpoint: c.LabDigest(hex.EncodeToString(binding[:])), audit: digest(append(binding[:], raw...))}
	return w, raw, nil
}

func writeWorkshopCheckpoint(dir string, t c.Tick, cp *runtime.LabCheckpoint, audit []byte) error {
	if len(cp.State)+len(audit)+8 > checkpointLimit {
		return errors.New("oversize workshop checkpoint")
	}
	var out bytes.Buffer
	gz, err := gzip.NewWriterLevel(&out, gzip.BestSpeed)
	if err != nil {
		return err
	}
	if err = binary.Write(gz, binary.BigEndian, uint64(len(cp.State))); err != nil {
		return err
	}
	if _, err = gz.Write(cp.State); err != nil {
		return err
	}
	if _, err = gz.Write(audit); err != nil {
		return err
	}
	if err = gz.Close(); err != nil {
		return err
	}
	return writeEvidence(filepath.Join(dir, checkpointName(t)), out.Bytes())
}

// Only use a validated index and a derived filename. RunLabWithInputs
// verifies the runtime digest before restoring or invoking the visitor.
func (r *workshopRun) checkpoint(i int) (*runtime.LabCheckpoint, []byte, error) {
	file, err := os.Open(filepath.Join(r.dir, checkpointName(r.windows[i].tick)))
	if err != nil {
		return nil, nil, err
	}
	defer file.Close()
	return r.decodeCheckpoint(i, file)
}

// decodeCheckpoint returns the runtime checkpoint and the audit ledger's
// bytes, both authenticated by the window's digests.
func (r *workshopRun) decodeCheckpoint(i int, reader io.Reader) (*runtime.LabCheckpoint, []byte, error) {
	var ledger []byte
	w := r.windows[i]
	gz, err := gzip.NewReader(io.LimitReader(reader, checkpointLimit))
	if err != nil {
		return nil, ledger, err
	}
	defer gz.Close()
	raw, err := io.ReadAll(io.LimitReader(gz, checkpointLimit+1))
	if err != nil || len(raw) < 8 || len(raw) > checkpointLimit {
		return nil, ledger, errors.New("invalid workshop checkpoint")
	}
	n := binary.BigEndian.Uint64(raw[:8])
	if n == 0 || n >= uint64(len(raw)-8) {
		return nil, ledger, errors.New("invalid workshop checkpoint length")
	}
	cp := &runtime.LabCheckpoint{State: raw[8 : 8+n]}
	audit := raw[8+n:]
	if count, err := hex.Decode(cp.Digest[:], []byte(w.checkpoint)); err != nil || count != 32 || digest(append(cp.Digest[:], audit...)) != w.audit {
		return nil, ledger, errors.New("audit checkpoint mismatch")
	}
	return cp, audit, nil
}

func readWorkshop(dir string) (*workshopRun, error) { return readTrip("workshop", dir) }

func readTrip(trip, dir string) (*workshopRun, error) {
	var e workshopEvidence
	if err := e.open(dir, false); err != nil {
		return nil, err
	}
	for _, name := range workshopFiles {
		f, err := os.Open(filepath.Join(dir, name))
		if err != nil {
			return nil, err
		}
		_, err = io.Copy(e.sums[name], f)
		if err = errors.Join(err, f.Close()); err != nil {
			return nil, err
		}
	}
	if err := checkWorkshopFiles(dir, &e); err != nil {
		return nil, err
	}
	r, err := prepareTrip(trip, filepath.Join(dir, "commands.jsonl"), dir)
	if err != nil {
		return nil, err
	}
	file, err := os.Open(filepath.Join(dir, "windows.csv"))
	if err != nil {
		return nil, err
	}
	defer file.Close()
	rows := csv.NewReader(io.LimitReader(file, 1<<24))
	rows.FieldsPerRecord = 8
	if _, err = rows.Read(); err != nil {
		return nil, err
	}
	for _, t := range r.ticks {
		fields, err := rows.Read()
		if err != nil {
			return nil, err
		}
		cursor, err := strconv.ParseInt(fields[1], 10, 64)
		if err != nil || cursor < 1 || fields[0] != fmt.Sprint(t) || fields[6] != string(r.input) || fields[7] != string(r.in.RunDigest) {
			return nil, errors.New("workshop checkpoint identity mismatch")
		}
		for _, field := range fields[2:6] {
			if _, err := hex.DecodeString(field); len(field) != 64 || err != nil {
				return nil, errors.New("invalid workshop digest")
			}
		}
		r.windows = append(r.windows, workshopWindow{tick: t, cursor: c.EventCursor(cursor), hash: c.LabDigest(fields[2]), events: c.LabDigest(fields[3]), checkpoint: c.LabDigest(fields[4]), audit: c.LabDigest(fields[5])})
	}
	if _, err = rows.Read(); err != io.EOF {
		return nil, errors.New("unexpected workshop window")
	}
	return r, nil
}

func (r *workshopRun) resume(index int) (c.LabDigest, error) {
	if index < 1 || index >= len(r.windows) {
		return "", errors.New("workshop window out of range")
	}
	start, end := r.windows[index-1], r.windows[index]
	cp, ledger, err := r.checkpoint(index - 1)
	if err != nil {
		return "", err
	}
	a, err := r.restoreAudit(ledger)
	if err != nil {
		return "", err
	}
	in := r.in
	in.Resume = cp
	closing := new(runtime.LabCheckpoint)
	in.Checkpoints = map[c.Tick]*runtime.LabCheckpoint{end.tick: closing}
	h := sha256.New()
	initial, checked := true, false
	_, err = runtime.RunLabWithInputs(r.data, end.tick, vegetationNow, in, func(s *world.State, events []c.WorldEvent) error {
		if initial {
			initial = false
			if s.Tick != start.tick || len(events) != 0 || s.DurableCursor() != start.cursor {
				return errors.New("wrong workshop resume cursor")
			}
			state, err := s.Hash()
			if err != nil || c.LabDigest(state) != start.hash {
				return errors.New("wrong workshop resume hash")
			}
			return a.inventory(s)
		}
		for _, e := range events {
			if err := digestEvent(h, e); err != nil {
				return err
			}
		}
		if err := a.visit(s, events); err != nil {
			return err
		}
		if s.Tick == end.tick {
			w, _, err := a.boundary(s, closing.Digest)
			if err != nil {
				return err
			}
			w.events = c.LabDigest(hex.EncodeToString(h.Sum(nil)))
			if w != end {
				return fmt.Errorf("workshop replay mismatch at %d: got %+v expected %+v", s.Tick, w, end)
			}
			checked = true
		}
		return nil
	})
	if err != nil {
		return "", err
	}
	if !checked {
		return "", errors.New("missing closing checkpoint")
	}
	// The last checkpoint never starts another window. Its stored
	// bytes must still match the independently generated closing state.
	stored, raw, err := r.checkpoint(index)
	if err != nil {
		return "", err
	}
	if _, err = r.restoreAudit(raw); err != nil {
		return "", err
	}
	if stored.Digest != closing.Digest || !bytes.Equal(stored.State, closing.State) {
		return "", errors.New("stored closing checkpoint mismatch")
	}
	return c.LabDigest(hex.EncodeToString(h.Sum(nil))), nil
}
