// Copyright 2026 The core-geth Authors
// This file is part of the core-geth library.
//
// The core-geth library is free software: you can redistribute it and/or modify
// it under the terms of the GNU Lesser General Public License as published by
// the Free Software Foundation, either version 3 of the License, or
// (at your option) any later version.
//
// The core-geth library is distributed in the hope that it will be useful,
// but WITHOUT ANY WARRANTY; without even the implied warranty of
// MERCHANTABILITY or FITNESS FOR A PARTICULAR PURPOSE. See the
// GNU Lesser General Public License for more details.
//
// You should have received a copy of the GNU Lesser General Public License
// along with the core-geth library. If not, see <http://www.gnu.org/licenses/>.

package ethash

import (
	"encoding/json"
	"math/rand"
	"testing"

	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/common/hexutil"
	"github.com/ethereum/go-ethereum/rpc"
)

func TestHashrateArgUnmarshal(t *testing.T) {
	tests := []struct {
		input   string
		want    uint64
		wantErr bool
	}{
		// Accepted by hexutil.Uint64 too.
		{input: `""`, want: 0},
		{input: `"0x0"`, want: 0},
		{input: `"0x500000"`, want: 0x500000},
		{input: `"0X500000"`, want: 0x500000},
		{input: `"0x1c30f8b"`, want: 0x1c30f8b}, // Claymore, odd length
		{input: `"0xABCDEF"`, want: 0xabcdef},
		{input: `"0xffffffffffffffff"`, want: 0xffffffffffffffff},
		// Leading zeros, rejected by hexutil.Uint64.
		{input: `"0x00"`, want: 0},
		{input: `"0x0500000"`, want: 0x500000},
		{input: `"0x0000000000500000"`, want: 0x500000},                 // ethminer getwork, 16 digits
		{input: `"0x00000000000000000000000000500000"`, want: 0x500000}, // ethminer stratum and T-Rex, 32 digits
		{input: `"0x0000000000000000000000000000000000000000000000000000000000500000"`, want: 0x500000},
		{input: `"0x0000000000000000000000000000000000000000000000000000000000000000"`, want: 0},
		{input: `"0x000000000000000000000000000000000000000000000000ffffffffffffffff"`, want: 0xffffffffffffffff},
		{input: `"0X00000000000000000000000000ABCDEF"`, want: 0xabcdef},
		// Rejected.
		{input: `5242880`, wantErr: true},
		{input: `null`, wantErr: true},
		{input: `true`, wantErr: true},
		{input: `"0x"`, wantErr: true},
		{input: `"500000"`, wantErr: true},
		{input: `"0xg00000"`, wantErr: true},
		{input: `"0x00g5"`, wantErr: true},
		{input: `"0x\u00305"`, wantErr: true}, // JSON escapes, as hexutil.Uint64
		// More than 64 bits, unpadded and padded.
		{input: `"0x10000000000000000"`, wantErr: true},
		{input: `"0x0000000000000000000000000000000000000000000000010000000000000000"`, wantErr: true},
		{input: `"0xffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffff"`, wantErr: true},
		// 65 hex digits.
		{input: `"0x00000000000000000000000000000000000000000000000000000000000500000"`, wantErr: true},
	}
	for _, tt := range tests {
		var h HashrateArg
		err := json.Unmarshal([]byte(tt.input), &h)
		if tt.wantErr {
			if err == nil {
				t.Errorf("%s: expected error, got %d", tt.input, h)
			}
			continue
		}
		if err != nil {
			t.Errorf("%s: unexpected error: %v", tt.input, err)
			continue
		}
		if uint64(h) != tt.want {
			t.Errorf("%s: got %#x, want %#x", tt.input, uint64(h), tt.want)
		}
	}
}

// TestHashrateArgMatchesUint64 checks that every input hexutil.Uint64 accepts
// decodes to the same value, so the only change is that leading zeros are
// accepted.
func TestHashrateArgMatchesUint64(t *testing.T) {
	const alphabet = `0xX1fFg" \\`
	rng := rand.New(rand.NewSource(1))
	for i := 0; i < 200000; i++ {
		b := make([]byte, rng.Intn(24))
		for j := range b {
			b[j] = alphabet[rng.Intn(len(alphabet))]
		}
		input := b
		if rng.Intn(2) == 0 {
			input = append(append([]byte(`"0x`), b...), '"')
		}
		var want hexutil.Uint64
		if err := json.Unmarshal(input, &want); err != nil {
			continue
		}
		var got HashrateArg
		if err := json.Unmarshal(input, &got); err != nil {
			t.Fatalf("%s: hexutil.Uint64 accepts it, HashrateArg fails: %v", input, err)
		}
		if uint64(got) != uint64(want) {
			t.Fatalf("%s: got %#x, hexutil.Uint64 gives %#x", input, uint64(got), uint64(want))
		}
	}
}

func TestHashrateArgRoundTrip(t *testing.T) {
	for _, v := range []HashrateArg{0, 0x500000, 0xffffffffffffffff} {
		enc, err := json.Marshal(v)
		if err != nil {
			t.Fatal(err)
		}
		var dec HashrateArg
		if err := json.Unmarshal(enc, &dec); err != nil {
			t.Fatalf("%s: %v", enc, err)
		}
		if dec != v {
			t.Fatalf("%s: got %#x, want %#x", enc, uint64(dec), uint64(v))
		}
	}
}

// TestSubmitHashrateRPCLeadingZeros submits a zero-padded hash rate through
// the JSON-RPC layer, as reported in core-geth #494.
func TestSubmitHashrateRPCLeadingZeros(t *testing.T) {
	ethash := NewTester(nil, false)
	defer ethash.Close()

	server := rpc.NewServer()
	defer server.Stop()
	for _, api := range ethash.APIs(nil) {
		if err := server.RegisterName(api.Namespace, api.Service); err != nil {
			t.Fatal(err)
		}
	}
	client := rpc.DialInProc(server)
	defer client.Close()

	calls := []struct {
		method string
		rate   string
		id     common.Hash
	}{
		{"eth_submitHashrate", "0x0000000000000000000000000000000000000000000000000000000000500000", common.HexToHash("0x01")},
		{"ethash_submitHashrate", "0x00000000000000000000000000300000", common.HexToHash("0x02")},
	}
	for _, c := range calls {
		var ok bool
		if err := client.Call(&ok, c.method, c.rate, c.id); err != nil {
			t.Fatalf("%s: %v", c.method, err)
		}
		if !ok {
			t.Fatalf("%s: returned false", c.method)
		}
	}
	if got, want := ethash.Hashrate(), float64(0x500000+0x300000); got != want {
		t.Fatalf("hashrate: got %v, want %v", got, want)
	}
}
