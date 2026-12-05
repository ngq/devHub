package anchor

import "testing"

func TestRelocate_ExactRelocatedAndDrifted(t *testing.T) {
	v1 := "line1\nline2\ntarget rule: status in [paid, completed]\nline4\nline5"
	ctx, ok := ExtractContext(v1, 3)
	if !ok {
		t.Fatalf("ExtractContext failed")
	}
	sig := Signature{LineNumber: 3, Context: ctx}

	// 1. 原位命中
	if res := Relocate(sig, v1, 40); res.Status != StatusExact || res.Line != 3 {
		t.Fatalf("expected exact line 3, got %+v", res)
	}

	// 2. 上方插入 2 行 → 重定位到第 5 行
	v2 := "newA\nnewB\n" + v1
	if res := Relocate(sig, v2, 40); res.Status != StatusRelocated || res.Line != 5 || res.OriginalLine != 3 {
		t.Fatalf("expected relocated line 5, got %+v", res)
	}

	// 3. 原文改写 → 判定 drifted
	v3 := "line1\nline2\ntarget rule: status in [paid, completed, refunded]\nline4\nline5"
	if res := Relocate(sig, v3, 40); res.Status != StatusDrifted {
		t.Fatalf("expected drifted, got %+v", res)
	}
}
