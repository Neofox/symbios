package runtime

import (
	"context"
	"fmt"
	"slices"
	"sync"

	"symbios/generated/go/contracts"
	"symbios/internal/world"
)

// CommandScript runs a command file. Each creature's commands run in file
// order, one at a time: the next is submitted once the previous is terminal.
// Different creatures' commands run side by side. A command that ends in any
// status but completed stops its creature's queue; the others go on.
type CommandScript struct {
	mu      sync.Mutex
	queues  []scriptQueue // in the order of each creature's first command
	stopped []contracts.ActionOutcome
}

type scriptQueue struct {
	creature contracts.EntityID
	commands []contracts.ActionCommand
	next     int  // the command to submit or wait for
	waiting  bool // commands[next] was submitted and was not yet terminal
	stopped  bool
}

// NewCommandScript queues validated commands by creature.
func NewCommandScript(cmds []contracts.ActionCommand) *CommandScript {
	c := &CommandScript{}
	for _, cmd := range cmds {
		i := slices.IndexFunc(c.queues, func(q scriptQueue) bool { return q.creature == cmd.CreatureID })
		if i < 0 {
			i = len(c.queues)
			c.queues = append(c.queues, scriptQueue{creature: cmd.CreatureID})
		}
		c.queues[i].commands = append(c.queues[i].commands, cmd)
	}
	return c
}

// Pump checks each queue's command in flight and submits the next one when it
// completed. Call it after Start and then after each committed tick (see
// Runtime.AfterTick), never concurrently with a tick: a command is restamped
// at the tick it is submitted.
func (c *CommandScript) Pump(ctx context.Context, r *Runtime) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	for i := range c.queues {
		q := &c.queues[i]
		for !q.stopped && q.next < len(q.commands) {
			cmd := q.commands[q.next]
			var o contracts.ActionOutcome
			if q.waiting {
				var ok bool
				if o, ok = r.Outcome(cmd.CommandID); !ok {
					return fmt.Errorf("runtime: command script lost the outcome of %s", cmd.CommandID)
				}
			} else {
				var err error
				if o, err = r.SubmitAction(ctx, restamp(cmd, r.currentTick())); err != nil {
					return err
				}
				q.waiting = true
			}
			if !world.Terminal(o.Status) {
				break
			}
			q.waiting = false
			if o.Status != contracts.ActionStatusCompleted {
				q.stopped = true
				c.stopped = append(c.stopped, o)
				reason := ""
				if o.ReasonCode != nil {
					reason = string(*o.ReasonCode)
				}
				r.cfg.Logger.Warn("runtime: command script stopped", "creature", q.creature, "command", o.CommandID,
					"status", o.Status, "reason", reason, "skipped", len(q.commands)-q.next-1)
				break
			}
			q.next++
		}
	}
	return nil
}

// Done reports whether every queue has finished or stopped.
func (c *CommandScript) Done() bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	for _, q := range c.queues {
		if !q.stopped && q.next < len(q.commands) {
			return false
		}
	}
	return true
}

// Stopped returns the outcomes that stopped a queue, in the order they did.
func (c *CommandScript) Stopped() []contracts.ActionOutcome {
	c.mu.Lock()
	defer c.mu.Unlock()
	return slices.Clone(c.stopped)
}

// restamp shifts a command's observation window to the submission tick, so a
// file written for tick 0 is neither expired nor stale when its turn comes.
func restamp(cmd contracts.ActionCommand, now contracts.Tick) contracts.ActionCommand {
	shift := now - cmd.ObservedTick
	cmd.ObservedTick = now
	cmd.ExpiresAtTick += shift
	return cmd
}

func (r *Runtime) currentTick() contracts.Tick {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.state.Tick
}
