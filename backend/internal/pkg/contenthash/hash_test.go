package contenthash

import "testing"

func TestDigestMarkdown_IgnoresWhitespaceAndTableAlignment(t *testing.T) {
	a := "| 字段 | 说明 |\r\n| --- | --- |\r\n| status | 有效订单 |\r\n\r\n\r\n正文第一行   "
	b := "|   字段   |   说明   |\n| ------- | -------- |\n| status  | 有效订单 |\n\n正文第一行\n"
	if DigestMarkdown(a) != DigestMarkdown(b) {
		t.Fatalf("expected identical digests, got %s vs %s\nnormA=%q\nnormB=%q",
			DigestMarkdown(a), DigestMarkdown(b), NormalizeMarkdown(a), NormalizeMarkdown(b))
	}

	c := "| 字段 | 说明 |\n| --- | --- |\n| status | 含退款订单 |\n\n正文第一行"
	if DigestMarkdown(a) == DigestMarkdown(c) {
		t.Fatalf("expected different digests when semantic content changes")
	}
}

func TestDigestArtifact_OrderIndependent(t *testing.T) {
	h1 := DigestArtifact(map[string]string{"ac.1": "aaa", "rules.1": "bbb"})
	h2 := DigestArtifact(map[string]string{"rules.1": "bbb", "ac.1": "aaa"})
	if h1 != h2 {
		t.Fatalf("artifact digest must be order-independent: %s != %s", h1, h2)
	}
}
