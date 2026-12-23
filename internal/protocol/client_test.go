package protocol

import (
	"errors"
	"testing"
)

func TestDecodeClient_Input_ReturnsInputWithDirection(t *testing.T) {
	// Arrange
	raw := []byte(`{"type":"input","data":{"seq":7,"dx":1,"dy":-1}}`)

	// Act
	msg, err := DecodeClient(raw)

	// Assert
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	input, ok := msg.(*Input)
	if !ok {
		t.Fatalf("msg is %T, want *Input", msg)
	}
	if input.Seq != 7 || input.DX != 1 || input.DY != -1 {
		t.Errorf("input = %+v, want seq=7 dx=1 dy=-1", input)
	}
}

func TestDecodeClient_Join_ReturnsJoinWithName(t *testing.T) {
	// Arrange
	raw := []byte(`{"type":"join","data":{"name":"Papa"}}`)

	// Act
	msg, err := DecodeClient(raw)

	// Assert
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	join, ok := msg.(*Join)
	if !ok {
		t.Fatalf("msg is %T, want *Join", msg)
	}
	if join.Name != "Papa" {
		t.Errorf("name = %q, want Papa", join.Name)
	}
}

func TestDecodeClient_JoinWithoutData_ReturnsEmptyJoin(t *testing.T) {
	// Arrange
	raw := []byte(`{"type":"join"}`)

	// Act
	msg, err := DecodeClient(raw)

	// Assert
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if join, ok := msg.(*Join); !ok || join.Name != "" {
		t.Errorf("msg = %+v, want empty *Join", msg)
	}
}

func TestDecodeClient_UnknownType_ReturnsErrUnknownType(t *testing.T) {
	// Arrange
	raw := []byte(`{"type":"dance","data":{}}`)

	// Act
	_, err := DecodeClient(raw)

	// Assert
	if !errors.Is(err, ErrUnknownType) {
		t.Errorf("err = %v, want ErrUnknownType", err)
	}
}

func TestDecodeClient_MalformedJSON_ReturnsError(t *testing.T) {
	// Arrange
	raw := []byte(`{"type":"input",`)

	// Act
	_, err := DecodeClient(raw)

	// Assert
	if err == nil {
		t.Error("expected an error for malformed JSON")
	}
}

func TestDecodeClient_Attack_ReturnsAttackWithTarget(t *testing.T) {
	// Arrange
	raw := []byte(`{"type":"attack","data":{"target":"m1"}}`)

	// Act
	msg, err := DecodeClient(raw)

	// Assert
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	attack, ok := msg.(*Attack)
	if !ok {
		t.Fatalf("msg is %T, want *Attack", msg)
	}
	if attack.Target != "m1" {
		t.Errorf("target = %q, want m1", attack.Target)
	}
}

func TestDecodeClient_Cast_ReturnsCastWithAbilityAndTarget(t *testing.T) {
	// Arrange
	raw := []byte(`{"type":"cast","data":{"ability":"fireball","target":"m1"}}`)

	// Act
	msg, err := DecodeClient(raw)

	// Assert
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	cast, ok := msg.(*Cast)
	if !ok {
		t.Fatalf("msg is %T, want *Cast", msg)
	}
	if cast.Ability != "fireball" || cast.Target != "m1" {
		t.Errorf("cast = %+v, want ability=fireball target=m1", cast)
	}
}

func TestDecodeClient_NewCommands_DecodeToTheirStructs(t *testing.T) {
	cases := []struct {
		raw   string
		check func(t *testing.T, msg any)
	}{
		{`{"type":"party_invite","data":{"target":"p2"}}`, func(t *testing.T, msg any) {
			if m, ok := msg.(*PartyInvite); !ok || m.Target != "p2" {
				t.Errorf("got %#v, want PartyInvite{p2}", msg)
			}
		}},
		{`{"type":"party_accept"}`, func(t *testing.T, msg any) {
			if _, ok := msg.(*PartyAccept); !ok {
				t.Errorf("got %#v, want *PartyAccept", msg)
			}
		}},
		{`{"type":"party_leave","data":{}}`, func(t *testing.T, msg any) {
			if _, ok := msg.(*PartyLeave); !ok {
				t.Errorf("got %#v, want *PartyLeave", msg)
			}
		}},
		{`{"type":"pickup","data":{"loot":"l3"}}`, func(t *testing.T, msg any) {
			if m, ok := msg.(*Pickup); !ok || m.Loot != "l3" {
				t.Errorf("got %#v, want Pickup{l3}", msg)
			}
		}},
		{`{"type":"use_item","data":{"index":2}}`, func(t *testing.T, msg any) {
			if m, ok := msg.(*UseItem); !ok || m.Index != 2 {
				t.Errorf("got %#v, want UseItem{2}", msg)
			}
		}},
		{`{"type":"unequip","data":{"slot":"weapon"}}`, func(t *testing.T, msg any) {
			if m, ok := msg.(*Unequip); !ok || m.Slot != "weapon" {
				t.Errorf("got %#v, want Unequip{weapon}", msg)
			}
		}},
		{`{"type":"quest_accept","data":{"quest":"wolf_cull"}}`, func(t *testing.T, msg any) {
			if m, ok := msg.(*QuestAccept); !ok || m.Quest != "wolf_cull" {
				t.Errorf("got %#v, want QuestAccept{wolf_cull}", msg)
			}
		}},
		{`{"type":"quest_complete","data":{"quest":"wolf_cull"}}`, func(t *testing.T, msg any) {
			if m, ok := msg.(*QuestComplete); !ok || m.Quest != "wolf_cull" {
				t.Errorf("got %#v, want QuestComplete{wolf_cull}", msg)
			}
		}},
		{`{"type":"quest_abandon","data":{"quest":"wolf_cull"}}`, func(t *testing.T, msg any) {
			if m, ok := msg.(*QuestAbandon); !ok || m.Quest != "wolf_cull" {
				t.Errorf("got %#v, want QuestAbandon{wolf_cull}", msg)
			}
		}},
	}
	for _, tc := range cases {
		t.Run(tc.raw, func(t *testing.T) {
			// Act
			msg, err := DecodeClient([]byte(tc.raw))

			// Assert
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			tc.check(t, msg)
		})
	}
}
