package model

import (
	"sync"
	"testing"

	"gorm.io/gorm/schema"
)

var schemaCache = sync.Map{}

// TestTicketUniqueIndexes 校验号票表的两组唯一索引字段齐全。
// 号序索引少了 kind，普通号与 VIP 号会共用同一个序号空间，A0001 与 V0001 直接撞索引；
// 幂等索引少了 user_id，不同用户的 request_id 撞车会互相挡住。
func TestTicketUniqueIndexes(t *testing.T) {
	s, err := schema.Parse(&Ticket{}, &schemaCache, schema.NamingStrategy{})
	if err != nil {
		t.Fatalf("parse schema: %v", err)
	}

	// ParseIndexes 返回的是指针切片，这里先按索引名建一张表再断言字段。
	byName := make(map[string]*schema.Index, len(s.ParseIndexes()))
	for _, idx := range s.ParseIndexes() {
		byName[idx.Name] = idx
	}

	tests := []struct {
		index string
		want  []string
	}{
		{index: "idx_ticket_seq", want: []string{"business_date", "kind", "seq"}},
		{index: "idx_user_request", want: []string{"user_id", "request_id"}},
	}
	for _, tt := range tests {
		t.Run(tt.index, func(t *testing.T) {
			idx, exists := byName[tt.index]
			if !exists {
				t.Fatalf("index %s not found", tt.index)
			}
			got := make([]string, 0, len(idx.Fields))
			for _, field := range idx.Fields {
				got = append(got, field.DBName)
			}
			if !sameFields(got, tt.want) {
				t.Fatalf("index %s fields = %v, want %v", tt.index, got, tt.want)
			}
		})
	}
}

// sameFields 判断两组字段名是否相同。
// 唯一索引的字段顺序不影响唯一性，所以按集合比较，不要求声明顺序一致。
func sameFields(got []string, want []string) bool {
	if len(got) != len(want) {
		return false
	}
	set := make(map[string]struct{}, len(got))
	for _, name := range got {
		set[name] = struct{}{}
	}
	for _, name := range want {
		if _, ok := set[name]; !ok {
			return false
		}
	}
	return true
}
