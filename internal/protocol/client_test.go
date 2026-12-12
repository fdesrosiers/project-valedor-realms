package protocol

import (
	"errors"
	"testing"
)

func TestDecodeClient_Input_ReturnsInputWithDirection(t *testing.T) {
	// Arrange
	raw := []byte(`{"type":"input","data":{"dx":1,"dy":-1}}`)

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
	if input.DX != 1 || input.DY != -1 {
		t.Errorf("input = %+v, want dx=1 dy=-1", input)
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
