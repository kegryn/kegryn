package tools

import (
	"errors"
	"fmt"
	"strings"
	"testing"
)

const emptyToolSchema = `{"type":"object","properties":{},"additionalProperties":false}`

func objectSchema(properties, required string) string {
	return `{"type":"object","properties":` + properties + `,"required":` + required + `,"additionalProperties":false}`
}

const queryProperties = `{"query":{"type":"string","description":"Search query","minLength":1,"maxLength":1000}}`

const accountProperties = `{"account_id":{"type":"string","description":"Account identifier","maxLength":21,"pattern":"acct_[A-Za-z0-9]{16}"},"include":{"type":"array","description":"Requested fields","maxItems":3,"uniqueItems":true,"items":{"type":"string","enum":["balance","plan","last_invoice"]}}}`

func TestRepresentativeToolSchemas(t *testing.T) {
	tests := []struct {
		name, schema, valid, invalid string
	}{
		{"call_status", emptyToolSchema, `{}`, `{"call_id":"x"}`},
		{
			"search_knowledge",
			objectSchema(queryProperties, `["query"]`),
			`{"query":"opening hours"}`,
			`{"query":""}`,
		},
		{
			"get_account",
			objectSchema(accountProperties, `["account_id"]`),
			`{"account_id":"acct_1234567890abcdef","include":["balance","plan"]}`,
			`{"account_id":"acct_1234567890abcdef","include":["plan","plan"]}`,
		},
		{
			"issue_refund",
			objectSchema(
				`{"account_id":{"type":"string","description":"Account","maxLength":21,"pattern":"acct_[A-Za-z0-9]{16}"},"amount_cents":{"type":"integer","description":"Amount","minimum":1,"maximum":50000},"reason":{"type":"string","description":"Reason","enum":["duplicate_charge","service_outage","goodwill"]}}`,
				`["account_id","amount_cents","reason"]`,
			),
			`{"account_id":"acct_1234567890abcdef","amount_cents":500,"reason":"goodwill"}`,
			`{"account_id":"acct_1234567890abcdef","amount_cents":50001,"reason":"goodwill"}`,
		},
		{
			"schedule_callback",
			objectSchema(
				`{"window_start":{"type":"string","description":"Start","maxLength":40,"format":"date-time"},"window_minutes":{"type":"integer","description":"Duration","enum":[15,30,60]},"channel":{"type":"string","description":"Channel","enum":["voice","sms"]}}`,
				`["window_start","window_minutes","channel"]`,
			),
			`{"window_start":"2027-01-01T10:00:00Z","window_minutes":30,"channel":"voice"}`,
			`{"window_start":"2027-01-01T10:00:00","window_minutes":30,"channel":"voice"}`,
		},
		{
			"transfer_department",
			objectSchema(
				`{"department":{"type":"string","description":"Department","enum":["billing","support","sales"]}}`,
				`["department"]`,
			),
			`{"department":"support"}`,
			`{"department":"unknown"}`,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			s, err := CompileSchema([]byte(tt.schema))
			if err != nil {
				t.Fatal(err)
			}
			if err := s.Validate([]byte(tt.valid)); err != nil {
				t.Fatal(err)
			}
			if err := s.Validate([]byte(tt.invalid)); err != ErrInvalidArguments {
				t.Fatalf("got %v", err)
			}
		})
	}
}

func TestSchemaRegistrationRejections(t *testing.T) {
	tests := map[string]string{
		"duplicate key":   `{"type":"object","type":"object","properties":{},"additionalProperties":false}`,
		"trailing JSON":   emptyToolSchema + `{}`,
		"open object":     `{"type":"object","properties":{},"additionalProperties":true}`,
		"missing closure": `{"type":"object","properties":{}}`,
		"nonobject root":  `{"type":"boolean"}`,
		"unknown keyword": objectSchema(
			`{"x":{"type":"boolean","description":"Flag","default":true}}`,
			`[]`,
		),
		"missing description": objectSchema(`{"x":{"type":"boolean"}}`, `[]`),
		"invalid description": objectSchema(`{"x":{"type":"boolean","description":""}}`, `[]`),
		"unbounded string":    objectSchema(`{"x":{"type":"string","description":"Value"}}`, `[]`),
		"unbounded number": objectSchema(
			`{"x":{"type":"number","description":"Value","minimum":0}}`,
			`[]`,
		),
		"unbounded array": objectSchema(
			`{"x":{"type":"array","description":"Values","items":{"type":"boolean"}}}`,
			`[]`,
		),
		"unknown required":   objectSchema(`{}`, `["x"]`),
		"duplicate required": objectSchema(queryProperties, `["query","query"]`),
		"duplicate enum": objectSchema(
			`{"x":{"type":"integer","description":"Value","enum":[1,1.0]}}`,
			`[]`,
		),
		"wrong enum type": objectSchema(
			`{"x":{"type":"integer","description":"Value","enum":[1,"2"]}}`,
			`[]`,
		),
		"inverted bounds": objectSchema(
			`{"x":{"type":"integer","description":"Value","minimum":2,"maximum":1}}`,
			`[]`,
		),
		"invalid format": objectSchema(
			`{"x":{"type":"string","description":"Value","maxLength":20,"format":"email"}}`,
			`[]`,
		),
		"invalid regex": objectSchema(
			`{"x":{"type":"string","description":"Value","maxLength":20,"pattern":"["}}`,
			`[]`,
		),
		"invalid uniqueness": objectSchema(
			`{"x":{"type":"array","description":"Values","maxItems":3,"items":{"type":"boolean"},"uniqueItems":"true"}}`,
			`[]`,
		),
		"oversized": emptyToolSchema + strings.Repeat(" ", maxSchemaBytes),
		"deep JSON": strings.Repeat("[", 40) + "0" + strings.Repeat("]", 40),
	}
	for name, schema := range tests {
		t.Run(name, func(t *testing.T) {
			if err := ValidateSchema([]byte(schema)); !errors.Is(err, ErrInvalidSchema) {
				t.Fatalf("got %v", err)
			}
			if err := ValidateArguments([]byte(schema), []byte("{}")); err != ErrInvalidSchema {
				t.Fatalf("runtime leaked error: %v", err)
			}
		})
	}
}

func TestPropertyNames(t *testing.T) {
	for _, name := range []string{"organizationId", "OrganizationID", "organization-id", "org_id", "taskId", "conversationId", "token", "scope", "principal", "subject", "knowledgeId", "documentId", "destination", "recipient", "to", "email", "emailTo", "replyTo", "webhookUrl", "callbackUrl", "url", "endpoint", "host", "phone", "msisdn", "account.id", "123account", "___", "é", "a" + strings.Repeat("b", 64)} {
		t.Run(name, func(t *testing.T) {
			props := fmt.Sprintf(`{%q:{"type":"boolean","description":"Flag"}}`, name)
			if err := ValidateSchema([]byte(objectSchema(props, `[]`))); !errors.Is(err, ErrInvalidSchema) {
				t.Fatalf("accepted %q", name)
			}
		})
	}
	for _, name := range []string{"account_id", "accountId", "window-start", "_flag"} {
		props := fmt.Sprintf(`{%q:{"type":"boolean","description":"Flag"}}`, name)
		if err := ValidateSchema([]byte(objectSchema(props, `[]`))); err != nil {
			t.Fatal(err)
		}
	}
	nested := objectSchema(
		`{"data":{"type":"array","description":"Rows","maxItems":3,"items":{"type":"object","properties":{"tenantId":{"type":"boolean","description":"Flag"}},"additionalProperties":false}}}`,
		`[]`,
	)
	if err := ValidateSchema([]byte(nested)); !errors.Is(err, ErrInvalidSchema) {
		t.Fatalf("nested reserved name: %v", err)
	}
}

func TestCompiledArguments(t *testing.T) {
	tests := []struct {
		name, properties string
		valid, invalid   []string
	}{
		{
			"pattern",
			`{"x":{"type":"string","description":"Value","maxLength":20,"pattern":"^foo|bar$"}}`,
			[]string{`{"x":"foo"}`, `{"x":"bar"}`},
			[]string{`{"x":"foobar"}`, `{"x":"xbar"}`, `{"x":"foo\n"}`},
		},
		{
			"numeric",
			`{"x":{"type":"integer","description":"Value","enum":[1,9007199254740993]}}`,
			[]string{`{"x":1.0}`, `{"x":1e0}`, `{"x":9007199254740993}`},
			[]string{`{"x":1.1}`, `{"x":9007199254740992}`, `{"x":1e999999}`},
		},
		{
			"unique objects",
			`{"x":{"type":"array","description":"Rows","maxItems":3,"uniqueItems":true,"items":{"type":"object","properties":{"a":{"type":"integer","description":"Value","minimum":0,"maximum":9},"b":{"type":"boolean","description":"Flag"}},"additionalProperties":false}}}`,
			[]string{`{"x":[{"a":1,"b":true},{"a":2,"b":true}]}`},
			[]string{`{"x":[{"a":1,"b":true},{"b":true,"a":1.0}]}`},
		},
		{
			"unique false",
			`{"x":{"type":"array","description":"Values","maxItems":3,"uniqueItems":false,"items":{"type":"boolean"}}}`,
			[]string{`{"x":[true,true]}`},
			[]string{`{"x":[true,true,true,true]}`},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			s, err := CompileSchema([]byte(objectSchema(tt.properties, `["x"]`)))
			if err != nil {
				t.Fatal(err)
			}
			for _, raw := range tt.valid {
				if err := s.Validate([]byte(raw)); err != nil {
					t.Errorf("%s: %v", raw, err)
				}
			}
			for _, raw := range tt.invalid {
				if err := s.Validate([]byte(raw)); err != ErrInvalidArguments {
					t.Errorf("%s: %v", raw, err)
				}
			}
		})
	}
}

func TestArgumentEnvelopeAndConcurrentReuse(t *testing.T) {
	raw := []byte(objectSchema(queryProperties, `["query"]`))
	s, err := CompileSchema(raw)
	if err != nil {
		t.Fatal(err)
	}
	for i := range raw {
		raw[i] = 0
	}
	for _, input := range []string{`{}`, `{"query":"a","query":"b"}`, `{"query":"a","extra":true}`, `{"query":"a"}{}`, `null`, `[]`, string([]byte{0xff}), strings.Repeat(" ", maxSchemaBytes+1)} {
		if err := s.Validate([]byte(input)); err != ErrInvalidArguments {
			t.Errorf("invalid input accepted: %v", err)
		}
	}
	var zero CompiledSchema
	if zero.Validate(nil) != ErrInvalidSchema || (*CompiledSchema)(nil).Validate(nil) != ErrInvalidSchema {
		t.Fatal("invalid compiled schema accepted")
	}
	for i := 0; i < 32; i++ {
		t.Run(fmt.Sprint(i), func(t *testing.T) {
			t.Parallel()
			for j := 0; j < 20; j++ {
				if err := s.Validate([]byte(`{"query":"hello"}`)); err != nil {
					t.Fatal(err)
				}
			}
		})
	}
}

func BenchmarkToolSchema(b *testing.B) {
	raw := []byte(objectSchema(accountProperties, `["account_id"]`))
	args := []byte(`{"account_id":"acct_1234567890abcdef","include":["balance","plan"]}`)
	s, err := CompileSchema(raw)
	if err != nil {
		b.Fatal(err)
	}
	b.Run("compile", func(b *testing.B) {
		b.ReportAllocs()
		for i := 0; i < b.N; i++ {
			if _, err := CompileSchema(raw); err != nil {
				b.Fatal(err)
			}
		}
	})
	b.Run("compile_and_validate", func(b *testing.B) {
		b.ReportAllocs()
		for i := 0; i < b.N; i++ {
			if err := ValidateArguments(raw, args); err != nil {
				b.Fatal(err)
			}
		}
	})
	b.Run("compiled_validate", func(b *testing.B) {
		b.ReportAllocs()
		for i := 0; i < b.N; i++ {
			if err := s.Validate(args); err != nil {
				b.Fatal(err)
			}
		}
	})
	b.Run("compiled_parallel", func(b *testing.B) {
		b.ReportAllocs()
		b.RunParallel(func(pb *testing.PB) {
			for pb.Next() {
				if err := s.Validate(args); err != nil {
					b.Error(err)
					return
				}
			}
		})
	})
}

func TestDateTimeWireFormat(t *testing.T) {
	schema, err := CompileSchema([]byte(objectSchema(
		`{"start":{"type":"string","description":"Start time","maxLength":64,"format":"date-time"}}`,
		`["start"]`,
	)))
	if err != nil {
		t.Fatal(err)
	}

	for _, test := range []struct {
		value string
		valid bool
	}{
		{"2028-02-29T09:00:00Z", true},
		{"2027-01-01T10:00:00.512+05:30", true},
		{"2027-01-01T10:00:00-03:30", true},
		{"2027-02-29T09:00:00Z", false},
		{"2027-01-01T10:00:00+24:00", false},
		{"2027-01-01T10:00:00+00:60", false},
		{"2027-01-01T10:00:00,5Z", false},
		{"2027-01-01T9:00:00Z", false},
	} {
		t.Run(test.value, func(t *testing.T) {
			err := schema.Validate([]byte(`{"start":"` + test.value + `"}`))
			if (!test.valid && err != ErrInvalidArguments) || (test.valid && err != nil) {
				t.Fatalf("valid = %t, got %v", test.valid, err)
			}
		})
	}
}
