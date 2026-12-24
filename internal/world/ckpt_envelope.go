package world

import (
	"bufio"
	"bytes"
	"compress/flate"
	"encoding/binary"
	"encoding/hex"
	"encoding/json/v2"
	"fmt"
	"hash/crc32"
	"io"

	"symbios/generated/go/contracts"
	"symbios/internal/blocks"
)

// MaxCheckpointBytes bounds the stored checkpoint, including framing and CRC.
// Durable stores enforce it before loading the payload.
const MaxCheckpointBytes = 256 << 20

// The private checkpoint is SYMB, version, header length, JSON header,
// one raw DEFLATE stream, then CRC-32/IEEE (little endian) of all preceding
// bytes. All lengths and the version prefix are minimal unsigned varints.
const (
	envelopeMagic    = "SYMB"
	envelopeVersion  = 23
	maxHeaderBytes   = 64 << 10
	maxEnvelopeBytes = MaxCheckpointBytes // also bound expansion
)

type checkpointHeader struct {
	Version     int                       `json:"version"`
	Protocol    contracts.ProtocolVersion `json:"protocol"`
	Bundle      string                    `json:"bundle"`
	Tick        contracts.Tick            `json:"tick"`
	EventCursor contracts.EventCursor     `json:"eventCursor"`
	Schedule    []ScheduleEntry           `json:"schedule"`
}

type section struct {
	tag  byte
	body []byte
}

// One tag, byte length and payload per member, always in this order.
// Fields and plants are binary. The other sections retain their own JSON.
const (
	tagWorldID byte = iota + 1
	tagSeed
	tagClock
	tagRNG
	tagNextEntity
	tagEntities
	tagCommands
	tagActions
	tagScenery
	tagResources
	tagBlocks
	tagLiquids
	tagInputs
	tagNextBody
	tagWeather
	tagAnimals
	tagMinds
	tagLetters
	tagFinds
	tagFields
	tagPlants
)

var envelopeTags = [...]byte{
	tagWorldID, tagSeed, tagClock, tagRNG, tagNextEntity, tagEntities,
	tagCommands, tagActions, tagScenery, tagResources, tagBlocks, tagLiquids,
	tagInputs, tagNextBody, tagWeather, tagAnimals, tagMinds, tagLetters, tagFinds, tagFields, tagPlants,
}

var sectionNames = [...]string{
	tagWorldID: "worldId", tagSeed: "seed", tagClock: "clock", tagRNG: "rng", tagNextEntity: "nextEntity",
	tagEntities: "entities", tagCommands: "commands", tagActions: "actions", tagScenery: "scenery",
	tagResources: "resourceCarries", tagBlocks: "blocks", tagLiquids: "liquids", tagInputs: "inputs",
	tagNextBody: "nextBody", tagWeather: "weather", tagAnimals: "animals", tagMinds: "minds", tagLetters: "letters", tagFinds: "finds", tagFields: "fields", tagPlants: "plants",
}

type sectionLimits [tagPlants + 1]uint64

// Bound the opaque bytes before inflating each section. These are generous
// ceilings for storage, separate from the exact counts checked by each codec.
// Use the whole volume, including empty chunks that edits can populate.
func (h checkpointHeader) sectionLimits(bundle *Bundle) sectionLimits {
	var limits sectionLimits
	for _, tag := range envelopeTags {
		limits[tag] = maxEnvelopeBytes
	}
	if bundle == nil {
		return limits // unbound framing tests
	}

	// IDs, integer counters, the PCG state, clock and four weather regions.
	for _, tag := range [...]byte{tagWorldID, tagSeed, tagRNG, tagNextEntity, tagNextBody} {
		limits[tag] = 64
	}
	limits[tagClock], limits[tagWeather] = 1024, 4096
	// The snapshot contract allows 4096 entities, each with up to 64
	// inventory stacks. Carries and scenery have at most one entry per owner.
	limits[tagEntities] = 4096 * (32 << 10)
	limits[tagResources] = 2 + 4096*128
	limits[tagAnimals] = 2 + 4096*512
	limits[tagMinds] = 2 + 4096*128
	limits[tagLetters] = 64 + maxLetters*(8<<10)
	limits[tagFinds] = 256 + 64*128
	limits[tagScenery] = 1024 + uint64(len(bundle.props))*128
	// The command book can grow independently of the terrain. Active paths
	// can cover the volume once per actor and input IDs have no length limit.
	// Commands, actions and inputs therefore retain the aggregate ceiling.

	// Each chunk has two run strings of at most 21848 bytes. Each body
	// carries at most 256 falls and 64 pending positions.
	chunks := bundle.start.ChunkCount()
	limits[tagBlocks] = uint64(min(chunks, maxExportedChunks))*(44<<10) + maxLiquidBodies*(64<<10)

	// Saturate before multiplying. Past this point even one byte per cell
	// exhausts the aggregate budget. A liquid can save dirty and waiting
	// cells per material, split queues, lips and scans per body and layer.
	cells := uint64(min(chunks, maxEnvelopeBytes/blocks.ChunkCells)) * blocks.ChunkCells
	_, height, _ := bundle.start.Size()
	limits[tagLiquids] = 1<<20 + cells*256*uint64(1+len(bundle.liquidSpecs)) + uint64(height)*maxLiquidBodies*128
	// Fixed ledgers and pool credits, then space for the patch, zone,
	// balances, routing and pending work even at every elevation.
	limits[tagFields] = 64<<10 + cells*1024

	// One stem and 16 seed cohorts per supporting face. Litter coalesces
	// on (face, species, age), with at most one new age per elapsed tick.
	// A validated tick is at most 2^53-1 and the catalog has <=256 species.
	limits[tagPlants] = 64 << 10
	if len(bundle.species) != 0 {
		litter := min(uint64(h.Tick+1)*uint64(len(bundle.species)), maxEnvelopeBytes/512)
		limits[tagPlants] += min(cells, 32768)*4096 + cells*(16+litter)*512
	}
	return limits
}

func unsupportedCheckpointVersion(version any) error {
	return fmt.Errorf("world: checkpoint version %v unsupported; this runtime restores version %d", version, envelopeVersion)
}

func (h checkpointHeader) validate() error {
	if h.Version != envelopeVersion {
		return unsupportedCheckpointVersion(h.Version)
	}
	if h.Protocol != contracts.CurrentProtocolVersion {
		return fmt.Errorf("world: checkpoint protocol %q unsupported; this runtime speaks %q", h.Protocol, contracts.CurrentProtocolVersion)
	}
	var id [32]byte
	if len(h.Bundle) != hex.EncodedLen(len(id)) {
		return fmt.Errorf("world: invalid checkpoint bundle ID")
	}
	if _, err := hex.Decode(id[:], []byte(h.Bundle)); err != nil {
		return fmt.Errorf("world: invalid checkpoint bundle ID: %w", err)
	}
	if h.Tick < 0 || h.Tick > 1<<53-1 {
		return fmt.Errorf("world: invalid checkpoint tick %d", h.Tick)
	}
	if h.EventCursor < 0 || h.EventCursor > 1<<53-1 {
		return fmt.Errorf("world: invalid checkpoint event cursor %d", h.EventCursor)
	}
	return nil
}

func encodeEnvelope(h checkpointHeader, sections []section) ([]byte, error) {
	return writeEnvelope(h, sections, nil)
}

// MarshalCheckpoint must apply the same limits as decodeEnvelopeForBundle.
func encodeEnvelopeForBundle(h checkpointHeader, sections []section, bundle *Bundle) ([]byte, error) {
	if bundle == nil || bundle.start == nil || bundle.ID() != h.Bundle {
		return nil, fmt.Errorf("world: checkpoint requires its original bundle")
	}
	return writeEnvelope(h, sections, bundle)
}

func writeEnvelope(h checkpointHeader, sections []section, bundle *Bundle) ([]byte, error) {
	if err := h.validate(); err != nil {
		return nil, err
	}
	header, err := json.Marshal(h)
	if err != nil {
		return nil, fmt.Errorf("world: encode checkpoint header: %w", err)
	}
	if len(header) > maxHeaderBytes {
		return nil, fmt.Errorf("world: checkpoint header too large")
	}
	if len(sections) != len(envelopeTags) {
		return nil, fmt.Errorf("world: checkpoint requires %d sections", len(envelopeTags))
	}
	var out bytes.Buffer
	out.WriteString(envelopeMagic)
	out.Write(binary.AppendUvarint(nil, envelopeVersion))
	out.Write(binary.AppendUvarint(nil, uint64(len(header))))
	out.Write(header)

	// Feed sections directly into the compressor without another full copy.
	w, err := flate.NewWriter(&out, flate.BestSpeed)
	if err != nil {
		return nil, err
	}
	var prefix [1 + binary.MaxVarintLen64]byte
	limits := h.sectionLimits(bundle)
	left := maxEnvelopeBytes
	for i, s := range sections {
		if s.tag != envelopeTags[i] {
			return nil, fmt.Errorf("world: checkpoint section %d, want %d", s.tag, envelopeTags[i])
		}
		prefix[0] = s.tag
		n := 1 + binary.PutUvarint(prefix[1:], uint64(len(s.body)))
		if len(s.body) > left-n || uint64(len(s.body)) > limits[s.tag] {
			return nil, fmt.Errorf("world: checkpoint section %d length exceeds expansion limit", s.tag)
		}
		left -= n + len(s.body)
		if _, err := w.Write(prefix[:n]); err != nil {
			return nil, err
		}
		if _, err := w.Write(s.body); err != nil {
			return nil, err
		}
	}
	if err := w.Close(); err != nil {
		return nil, fmt.Errorf("world: compress checkpoint: %w", err)
	}
	if out.Len() > MaxCheckpointBytes-crc32.Size {
		return nil, fmt.Errorf("world: compressed checkpoint too large")
	}
	return binary.LittleEndian.AppendUint32(out.Bytes(), crc32.ChecksumIEEE(out.Bytes())), nil
}

// Refuse overlong encodings, truncation and overflow before any conversion
// to a slice index. A zero byte count always means failure.
func envelopeUint(b []byte) (uint64, int) {
	v, n := binary.Uvarint(b)
	if n <= 0 || n > 1 && b[n-1] == 0 {
		return 0, 0
	}
	return v, n
}

func decodeEnvelope(b []byte) (checkpointHeader, map[byte][]byte, error) {
	return readEnvelope(b, nil, maxEnvelopeBytes)
}

// RestoreCheckpoint uses this entry point so incompatible bundles fail
// before opening the compressed stream.
func decodeEnvelopeForBundle(b []byte, bundle *Bundle) (checkpointHeader, map[byte][]byte, error) {
	if bundle == nil {
		return checkpointHeader{}, nil, fmt.Errorf("world: checkpoint requires its original bundle")
	}
	return readEnvelope(b, bundle, maxEnvelopeBytes)
}

func readEnvelope(b []byte, bundle *Bundle, limit int) (checkpointHeader, map[byte][]byte, error) {
	var h checkpointHeader
	if len(b) > limit {
		return h, nil, fmt.Errorf("world: compressed checkpoint too large")
	}
	if !bytes.HasPrefix(b, []byte(envelopeMagic)) {
		return h, nil, fmt.Errorf("world: invalid checkpoint magic, expected %s", envelopeMagic)
	}
	version, n := envelopeUint(b[len(envelopeMagic):])
	if n == 0 {
		return h, nil, fmt.Errorf("world: invalid checkpoint version")
	}
	if version != envelopeVersion {
		return h, nil, unsupportedCheckpointVersion(version)
	}
	end := len(b) - crc32.Size
	if binary.LittleEndian.Uint32(b[end:]) != crc32.ChecksumIEEE(b[:end]) {
		return h, nil, fmt.Errorf("world: checkpoint checksum mismatch")
	}
	start := len(envelopeMagic) + n
	if end <= start {
		return h, nil, fmt.Errorf("world: missing checkpoint header")
	}
	length, n := envelopeUint(b[start:end])
	start += n
	if n == 0 || length > maxHeaderBytes || length > uint64(end-start) {
		return h, nil, fmt.Errorf("world: invalid checkpoint header length")
	}
	body := start + int(length)
	// Require even zero-valued counters and every schedule member.
	if err := decodeCompleteRecord(b[start:body], &h, "header"); err != nil {
		return h, nil, fmt.Errorf("world: decode checkpoint header and schedule: %w", err)
	}
	if err := h.validate(); err != nil {
		return h, nil, err
	}
	if bundle != nil && (bundle.ID() != h.Bundle || bundle.start == nil) {
		return h, nil, fmt.Errorf("world: checkpoint requires its original bundle")
	}
	// bytes.Reader implements io.ByteReader, so flate cannot buffer past
	// the end of the stream and hide trailing compressed bytes.
	stored := bytes.NewReader(b[body:end])
	z := flate.NewReader(stored)
	defer z.Close()
	sections, err := decodeSections(bufio.NewReader(z), limit, h.sectionLimits(bundle))
	if err != nil {
		return h, nil, err
	}
	if stored.Len() != 0 {
		return h, nil, fmt.Errorf("world: trailing compressed checkpoint bytes")
	}
	return h, sections, nil
}

// readSection grows only with bytes actually produced, doubling up to the
// declared size. A forged length followed by EOF never reserves that size,
// and the result keeps no spare capacity.
func readSection(r io.Reader, size int) ([]byte, error) {
	data := make([]byte, 0, min(size, 64<<10))
	for len(data) < size {
		if len(data) == cap(data) {
			next := make([]byte, len(data), len(data)+min(cap(data), size-len(data)))
			copy(next, data)
			data = next
		}
		n, err := r.Read(data[len(data):cap(data)])
		data = data[:len(data)+n]
		if err == io.EOF {
			break
		}
		if err != nil {
			return data, err
		}
	}
	return data, nil
}

func decodeSections(r *bufio.Reader, left int, limits sectionLimits) (map[byte][]byte, error) {
	sections := make(map[byte][]byte, len(envelopeTags))
	for _, want := range envelopeTags {
		tag, err := r.ReadByte()
		if err != nil {
			return nil, fmt.Errorf("world: missing checkpoint section %d (%s): %w", want, sectionNames[want], err)
		}
		if tag != want {
			return nil, fmt.Errorf("world: checkpoint section %d, want %d (%s)", tag, want, sectionNames[want])
		}
		// Peek may return fewer bytes at the end of the last section.
		prefix, _ := r.Peek(binary.MaxVarintLen64)
		size, n := envelopeUint(prefix)
		left -= 1 + n
		if n == 0 || left < 0 || size > uint64(left) || size > limits[tag] {
			return nil, fmt.Errorf("world: invalid checkpoint section %d length", tag)
		}
		r.Discard(n)
		left -= int(size)
		data, err := readSection(r, int(size))
		if err != nil {
			return nil, fmt.Errorf("world: checkpoint section %d length %d, read %d bytes: %w", tag, size, len(data), err)
		}
		if len(data) != int(size) {
			return nil, fmt.Errorf("world: checkpoint section %d length %d, read %d bytes", tag, size, len(data))
		}
		sections[tag] = data
	}
	if _, err := r.ReadByte(); err != io.EOF {
		if err != nil {
			return nil, fmt.Errorf("world: decompress checkpoint: %w", err)
		}
		return nil, fmt.Errorf("world: trailing uncompressed checkpoint bytes")
	}
	return sections, nil
}
