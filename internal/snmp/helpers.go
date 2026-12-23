package snmp

import (
	"fmt"
	"math/big"
	"strconv"
	"strings"

	"github.com/gosnmp/gosnmp"
)

func walkTable(client *gosnmp.GoSNMP, oid string) (map[int]any, error) {
	pdus, err := client.BulkWalkAll(oid)
	if err != nil {
		return nil, err
	}
	values := make(map[int]any, len(pdus))
	for _, pdu := range pdus {
		index, err := singleIndex(pdu.Name, oid)
		if err != nil {
			return nil, err
		}
		values[index] = pdu.Value
	}
	return values, nil
}

func singleIndex(name, base string) (int, error) {
	indices, err := suffixIndices(name, base)
	if err != nil {
		return 0, err
	}
	if len(indices) != 1 || indices[0] > uint64(^uint(0)>>1) {
		return 0, fmt.Errorf("unexpected SNMP table index in OID %q", name)
	}
	return int(indices[0]), nil
}

func suffixIndices(name, base string) ([]uint64, error) {
	name = strings.TrimPrefix(name, ".")
	base = strings.TrimPrefix(base, ".")
	prefix := base + "."
	if !strings.HasPrefix(name, prefix) {
		return nil, fmt.Errorf("SNMP OID %q is outside table %q", name, base)
	}
	parts := strings.Split(strings.TrimPrefix(name, prefix), ".")
	indices := make([]uint64, len(parts))
	for i, part := range parts {
		value, err := strconv.ParseUint(part, 10, 32)
		if err != nil {
			return nil, fmt.Errorf("invalid SNMP table index in OID %q: %w", name, err)
		}
		indices[i] = value
	}
	return indices, nil
}

func uintValue(value any) (uint64, bool) {
	if value == nil {
		return 0, false
	}
	switch value.(type) {
	case int, int32, int64, uint, uint32, uint64, *big.Int, big.Int:
	default:
		return 0, false
	}
	number := gosnmp.ToBigInt(value)
	if number == nil || number.Sign() < 0 || !number.IsUint64() {
		return 0, false
	}
	return number.Uint64(), true
}

func uintValueEquals(value any, expected uint64) bool {
	number, ok := uintValue(value)
	return ok && number == expected
}

func stringValue(value any) string {
	switch typed := value.(type) {
	case []byte:
		return string(typed)
	case string:
		return typed
	default:
		return fmt.Sprint(value)
	}
}
