extends SceneTree
## Run: godot --headless --path client --script res://tests/run_tests.gd

const Movement = preload("res://movement.gd")
const Prediction = preload("res://prediction.gd")

var failures := 0


func _init() -> void:
	test_movement_matches_server()
	test_delay_is_not_an_error()
	test_replay_finds_the_real_error()
	test_delayed_server_never_corrects_a_good_prediction()
	test_small_error_slides_and_big_one_snaps()
	print("FAILED: %d" % failures if failures > 0 else "all client tests passed")
	quit(1 if failures > 0 else 0)


func check(ok: bool, message: String) -> void:
	if not ok:
		failures += 1
		printerr("FAIL ", message)


## The Go server wrote these cases with its own results: we must find the same.
func test_movement_matches_server() -> void:
	var cases = JSON.parse_string(FileAccess.get_file_as_string("res://tests/movement_cases.json"))
	check(cases is Array and cases.size() > 0, "movement_cases.json is missing or empty")
	for c in cases:
		var m := _movement(c.grid)
		var x: float = c.start[0]
		var y: float = c.start[1]
		for i in c.inputs.size():
			var moved := m.step(x, y, c.inputs[i][0], c.inputs[i][1], float(c.speed) * float(c.dt))
			x = moved[0]
			y = moved[1]
			var want: Array = c.positions[i]
			if absf(x - want[0]) > 1e-9 or absf(y - want[1]) > 1e-9:
				check(false, "%s, step %d: got (%.9f, %.9f), server has %s" % [c.name, i, x, y, want])
				break


## "11.50, processed up to 8" when we are at 12.00 after input 10: right.
func test_delay_is_not_an_error() -> void:
	var p := _prediction(9.5)
	for seq in range(1, 11):
		p.apply_input(seq, Vector2.RIGHT)
	p.reconcile(11.5, 1.5, 8, 5.0)
	check(is_equal_approx(p.x, 12.0) and p.last_error < 1e-6, "delay: x = %f, error = %f" % [p.x, p.last_error])


## "18.75, processed up to 5" when we are at 20.00 after input 8: 0.50 off.
func test_replay_finds_the_real_error() -> void:
	var p := _prediction(18.0)
	for seq in range(1, 9):
		p.apply_input(seq, Vector2.RIGHT)
	p.reconcile(18.75, 1.5, 5, 5.0)
	check(is_equal_approx(p.x, 19.5) and is_equal_approx(p.last_error, 0.5), "replay: x = %f, error = %f" % [p.x, p.last_error])
	check(p.pending.size() == 3, "replay: inputs 6, 7, 8 should still be pending")


## A server answering 4 steps late, while we walk around and into walls.
func test_delayed_server_never_corrects_a_good_prediction() -> void:
	var p := _prediction(1.5)
	var m := _movement(_corridor())
	var sx := 1.5
	var sy := 1.5
	var dirs := [Vector2(1, 0), Vector2(1, -1), Vector2(-1, 1), Vector2(-1, 0)]
	var sent: Array = []
	for seq in range(1, 200):
		@warning_ignore("integer_division")
		var dir: Vector2 = dirs[(seq / 15) % 4]
		p.apply_input(seq, dir)
		sent.append(dir)
		if seq > 4:
			var late: Vector2 = sent[seq - 5]
			var moved := m.step(sx, sy, late.x, late.y, 5.0 * 0.05)
			sx = moved[0]
			sy = moved[1]
			p.reconcile(sx, sy, seq - 4, 5.0)
	check(p.worst_error < 1e-5, "delayed server: worst error = %f" % p.worst_error)


func test_small_error_slides_and_big_one_snaps() -> void:
	var p := _prediction(10.0)
	var before := p.display(1.0, 0.0)
	p.reconcile(9.5, 1.5, 0, 5.0)
	check(p.display(1.0, 0.0).is_equal_approx(before), "a small correction must not jump")
	check(absf(p.display(1.0, 1.0).x - 9.5) < 0.01, "a small correction must end at the server's position")
	p.reconcile(20.0, 1.5, 0, 5.0)
	check(absf(p.display(0.0, 0.0).x - 20.0) < 0.01, "a respawn must not slide across the map")


func _prediction(start_x: float) -> Prediction:
	var p := Prediction.new(_movement(_corridor()), 0.05)
	p.reconcile(start_x, 1.5, 0, 5.0)
	return p


func _corridor() -> Array:
	return ["#".repeat(40), "#" + ".".repeat(38) + "#", "#".repeat(40)]


func _movement(rows: Array) -> Movement:
	var walls: Array = []
	for row in rows.size():
		for col in rows[row].length():
			if rows[row][col] == "#":
				walls.append([col, row])
	return Movement.new(rows[0].length(), rows.size(), walls)
