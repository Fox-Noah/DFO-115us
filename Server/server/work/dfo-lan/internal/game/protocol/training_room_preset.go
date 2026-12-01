package protocol

// NOTI2608 TRAINING_ROOM_PRESET_INFO is pushed once per entry before the
// inventory frames. The official session of 20261006 (t=192.02, 1591.495,
// 1600.451) always carried the same 264-byte body of zeroes: a character
// without a saved training-room preset. The local server does not persist
// preset state, so the empty preset is the correct restore payload.
func TrainingRoomPresetInfo() []byte { return make([]byte, 264) }
