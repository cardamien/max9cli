package cmd

import (
	"fmt"
	"testing"
)

func TestChunkOpsKeepsObjectsWholeAndCordsLast(t *testing.T) {
	ops := []batchOp{{"get_avoid_rect_position", map[string]any{}}, {"patcher_setattr", map[string]any{}}}
	for i := 0; i < 20; i++ {
		ops = append(ops, batchOp{"add_object", map[string]any{"obj_type": "cycle~", "varname": fmt.Sprint("o", i)}})
		ops = append(ops, batchOp{"set_object_attribute", map[string]any{"varname": fmt.Sprint("o", i)}})
	}
	for i := 0; i < 6; i++ {
		ops = append(ops, batchOp{"add_object", map[string]any{"obj_type": "live.dial"}})
	}
	ops = append(ops, batchOp{"connect_objects", map[string]any{}}, batchOp{"connect_objects", map[string]any{}})
	ch := chunkOps(ops)
	// 20 plain (16 + 4) then 6 live.* (weight 2): 4 + 6*2 = 16 fit in chunk 2; cords in chunk 3.
	if len(ch) != 3 {
		t.Fatalf("want 3 chunks, got %d", len(ch))
	}
	total := 0
	for _, c := range ch {
		if c[0].Action != "get_avoid_rect_position" {
			t.Fatal("chunk without preflight")
		}
		total += len(c) - 1
		for j, op := range c {
			if op.Action == "set_object_attribute" && c[j-1].Action != "add_object" {
				t.Fatal("attribute separated from its object")
			}
		}
	}
	if total != len(ops)-1 {
		t.Fatalf("ops lost: %d of %d", total, len(ops)-1)
	}
	if last := ch[2]; last[1].Action != "connect_objects" || len(last) != 3 {
		t.Fatalf("cords not in last chunk: %+v", last)
	}
}

func TestChunkOpsSmallSpecIsOneChunk(t *testing.T) {
	ops := []batchOp{{"get_avoid_rect_position", map[string]any{}}, {"add_object", map[string]any{"obj_type": "t"}}, {"connect_objects", map[string]any{}}}
	if n := len(chunkOps(ops)); n != 1 {
		t.Fatalf("got %d chunks", n)
	}
}
