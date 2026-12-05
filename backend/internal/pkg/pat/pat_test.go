package pat

import "testing"

func TestPAT_GenerateAndHash(t *testing.T) {
	plain, h, err := Generate()
	if err != nil {
		t.Fatal(err)
	}
	if !IsPATFormat(plain) {
		t.Fatalf("unexpected PAT format: %s", plain)
	}
	if Hash(plain) != h || len(h) != 64 {
		t.Fatalf("hash mismatch: got %s", h)
	}
}

func TestPAT_IntersectWithRolesAndAIInvariant(t *testing.T) {
	all, err := ParseScopes([]string{"read", "comment", "write", "review", "advance"})
	if err != nil {
		t.Fatal(err)
	}

	// 1. 人类开发 + 全 scopes 令牌 → 全能力
	devEff := Intersect(all, []string{"dev"}, "human")
	if !devEff.Read || !devEff.Write || !devEff.Review || !devEff.Advance {
		t.Fatalf("expected full dev capabilities, got %+v", devEff)
	}

	// 2. 人类开发 + 只读令牌 → 收缩为只读
	roEff := Intersect([]Scope{ScopeRead}, []string{"dev"}, "human")
	if !roEff.Read || roEff.Write || roEff.Review || roEff.Advance {
		t.Fatalf("expected read-only capabilities, got %+v", roEff)
	}

	// 3. AI 账号即便被误授 admin 角色与全 scopes 令牌，硬不变量仍禁止 review 与 advance
	aiEff := Intersect(all, []string{"admin", "ai"}, "ai")
	if !aiEff.Read || !aiEff.Write {
		t.Fatalf("expected AI to retain read/write, got %+v", aiEff)
	}
	if aiEff.Review || aiEff.Advance {
		t.Fatalf("AI must NEVER be granted review or advance capabilities: %+v", aiEff)
	}

	// 4. viewer 角色即便拿到 write 令牌 → 收缩为只读
	vEff := Intersect(all, []string{"viewer"}, "human")
	if !vEff.Read || vEff.Comment || vEff.Write {
		t.Fatalf("viewer must remain read-only, got %+v", vEff)
	}
}
