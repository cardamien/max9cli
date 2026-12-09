// cmd/apply_chunk.go
package cmd

import (
	"strings"

	"github.com/Cardamien/max9cli/transport"
)

// Big specs are sent in chunks. Measured 2026-11-24 (rules/builds.md): one batch of 192 objects
// (about 2,000 operations) timed out and Max built nothing; 16 objects per batch built in full, and
// `live.*` objects with parameter attributes (about 0.5 s each) needed 8. Each object counts
// objectWeight (2 for live.*), a chunk holds up to chunkBudget, and cords go in chunks of
// cordChunk after every object exists.
var (
	chunkBudget = 16
	cordChunk   = 200
)

func objectWeight(objType string) int {
	if strings.HasPrefix(objType, "live.") {
		return 2
	}
	return 1
}

// chunkOps splits BatchOps' output (avoid-rect preflight, patcher attrs and removals, then each
// object's add followed by its attributes and messages, then cords) into batches that each start
// with the preflight. An object's add and its settings always travel together.
func chunkOps(ops []batchOp) [][]batchOp {
	if len(ops) == 0 {
		return nil
	}
	// A spec that fits one chunk is sent as it is: one batch, as before chunking existed.
	tw, tc := 0, 0
	for _, op := range ops {
		switch op.Action {
		case "add_object":
			t, _ := op.Params["obj_type"].(string)
			tw += objectWeight(t)
		case "connect_objects":
			tc++
		}
	}
	if tw <= chunkBudget && tc <= cordChunk {
		return [][]batchOp{ops}
	}
	pre := ops[0]
	body := ops
	if pre.Action == "get_avoid_rect_position" {
		body = ops[1:]
	} else {
		pre = batchOp{Action: "get_avoid_rect_position", Params: map[string]any{}}
	}
	var chunks [][]batchOp
	cur := []batchOp{pre}
	weight, cords := 0, 0
	flush := func() {
		if len(cur) > 1 {
			chunks = append(chunks, cur)
		}
		cur = []batchOp{pre}
		weight, cords = 0, 0
	}
	for _, op := range body {
		switch op.Action {
		case "add_object":
			t, _ := op.Params["obj_type"].(string)
			w := objectWeight(t)
			if weight > 0 && weight+w > chunkBudget {
				flush()
			}
			weight += w
		case "connect_objects":
			if weight > 0 || cords >= cordChunk {
				flush()
			}
			cords++
		}
		cur = append(cur, op)
	}
	flush()
	return chunks
}

// sendBatchChunked sends the chunks in order and stops at the first that fails. The merged result
// has the shape of one batch_operations answer over the original ops: completed counts the
// original operations that ran, errors carry indexes into the original ops (each chunk's own
// preflight maps to index 0).
func sendBatchChunked(ops []batchOp) (*transport.Response, int, error) {
	chunks := chunkOps(ops)
	if len(chunks) <= 1 {
		r, err := sendBatch(ops, true)
		return r, 1, err
	}
	// chunkOps adds its own preflight when the ops do not start with one: that one is no original op.
	completed, start := 0, 0 // start: original index of the chunk's first op after its preflight
	if ops[0].Action == "get_avoid_rect_position" {
		completed, start = 1, 1
	}
	for i, ch := range chunks {
		r, err := sendBatch(ch, true)
		if err != nil {
			return nil, i + 1, err
		}
		if n := batchCompleted(r); n > 1 {
			completed += n - 1
		}
		res, _ := r.Result.(map[string]any)
		el, _ := res["errors"].([]any)
		for _, e := range el {
			if em, ok := e.(map[string]any); ok {
				if idx, ok := em["index"].(float64); ok && idx > 0 {
					em["index"] = idx - 1 + float64(start)
				}
			}
		}
		if !r.Success {
			// A failed chunk reported its own count and indexes: give the caller the whole batch's.
			merged := map[string]any{"completed": float64(completed)}
			if len(el) > 0 {
				merged["errors"] = el
			}
			return &transport.Response{ID: r.ID, Success: false, Result: merged, Errors: r.Errors}, i + 1, nil
		}
		if len(el) > 0 {
			return &transport.Response{Success: true, Result: map[string]any{"completed": float64(completed), "errors": el}}, i + 1, nil
		}
		start += len(ch) - 1
	}
	return &transport.Response{Success: true, Result: map[string]any{"completed": float64(completed)}}, len(chunks), nil
}
