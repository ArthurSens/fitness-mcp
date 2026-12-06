package fitenc

import (
	"encoding/binary"
	"testing"
	"time"
)

// Independent bitwise CRC and definition parser check the wire format, scales,
// omission of unknown values and preservation of an explicitly supplied zero.
func TestWeightWireFormat(t *testing.T) {
	zero, fat := 0.0, 18.25
	stamp := time.Date(2026, 12, 1, 1, 0, 0, 0, time.UTC)
	data := EncodeWeight(Weight{Time: stamp, WeightKG: 76.3, PercentFat: &fat, PercentHydration: &zero})
	crc := func(data []byte) uint16 {
		var c uint16
		for _, b := range data {
			c ^= uint16(b)
			for range 8 {
				if c&1 != 0 {
					c = (c >> 1) ^ 0xA001
				} else {
					c >>= 1
				}
			}
		}
		return c
	}
	if crc(data) != 0 || crc(data[:14]) != 0 || string(data[8:12]) != ".FIT" || int(binary.LittleEndian.Uint32(data[4:])) != len(data)-16 {
		t.Fatal("header/CRC")
	}
	found := false
	for pos := 14; pos < len(data)-2; {
		if data[pos]&0x40 == 0 {
			t.Fatal("expected definition")
		}
		global := binary.LittleEndian.Uint16(data[pos+3:])
		n := int(data[pos+5])
		defs := data[pos+6 : pos+6+n*3]
		pos += 6 + n*3 + 1
		fields := map[byte]uint32{}
		for i := 0; i < n; i++ {
			number, size := defs[i*3], int(defs[i*3+1])
			var value uint32
			for j := 0; j < size; j++ {
				value |= uint32(data[pos+j]) << uint(8*j)
			}
			fields[number] = value
			pos += size
		}
		if global == 30 {
			found = true
			if fields[0] != 7630 || fields[1] != 1825 || fields[2] != 0 || len(fields) != 4 {
				t.Fatalf("fields %v", fields)
			}
			if fields[253] != uint32(stamp.Unix()-631065600) {
				t.Fatal("timestamp")
			}
		}
	}
	if !found {
		t.Fatal("no weight_scale message")
	}
}
