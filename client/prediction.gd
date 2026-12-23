extends RefCounted
## Client-side prediction and reconciliation, for our own player only.
##
##   key held ──> apply_input: move NOW, and remember the input
##   server   ──> reconcile:   server position + inputs it hasn't processed yet
##
## Three positions, not to be confused:
##   - the server's last position: true, but old (the ghost in the F3 view)
##   - x, y: where we predict we are now, moving in steps of 1/20 s
##   - display(): what is drawn, smooth at any frame rate

const Movement = preload("res://movement.gd")

const SNAP_DISTANCE := 2.0   # tiles: beyond this it's a teleport (respawn), don't slide
const CORRECTION_RATE := 10.0 # how fast a mistake is smoothed out (higher = faster)
const NOTICEABLE := 0.001    # tiles: smaller differences are only rounding

var movement: Movement
var step_time: float
var speed := 0.0             # tiles/s, from the server: already includes slow and stun
var ready := false           # false until the first server position
var x := 0.0
var y := 0.0
var pending: Array = []      # inputs sent but not confirmed: [{seq, x, y}], oldest first
var last_error := 0.0        # real error found by the last reconcile, in tiles
var worst_error := 0.0

var _previous := Vector2.ZERO    # predicted position one step ago
var _correction := Vector2.ZERO  # past mistake still being smoothed out


func _init(p_movement: Movement, p_step_time: float) -> void:
	movement = p_movement
	step_time = p_step_time


## Prediction: apply one input immediately, without waiting for the server.
func apply_input(seq: int, dir: Vector2) -> void:
	pending.append({"seq": seq, "x": dir.x, "y": dir.y})
	if ready:
		_previous = Vector2(x, y)
		_move(dir.x, dir.y)


## Reconciliation: the server says where we were after input `confirmed`.
func reconcile(server_x: float, server_y: float, confirmed: int, server_speed: float) -> void:
	var predicted := Vector2(x, y)
	speed = server_speed

	# 1. Start from the truth.
	x = server_x
	y = server_y
	# 2. Forget the inputs it already includes.
	while not pending.is_empty() and pending[0].seq <= confirmed:
		pending.pop_front()
	# 3. Replay the others.
	for input in pending:
		_move(input.x, input.y)

	var now := Vector2(x, y)
	if not ready:
		ready = true
		_previous = now
		return

	# Only NOW is the comparison fair: both positions are "after our last input".
	var error := predicted - now
	last_error = error.length()
	worst_error = maxf(worst_error, last_error)
	if last_error < NOTICEABLE:
		return   # the usual case: we guessed right
	if last_error > SNAP_DISTANCE:
		_previous = now
		_correction = Vector2.ZERO
		return
	# The server wins at once in x, y, but the drawing starts from where it was
	# and slides over: shift everything by the error, then let it fade out.
	_previous -= error
	_correction += error


## What to draw. progress goes from 0 to 1 between two steps: we glide from the
## previous step to the current one instead of jumping 20 times per second.
func display(progress: float, delta: float) -> Vector2:
	_correction *= exp(-CORRECTION_RATE * delta)   # same speed at any frame rate
	return _previous.lerp(Vector2(x, y), clampf(progress, 0.0, 1.0)) + _correction


func _move(dir_x: float, dir_y: float) -> void:
	var moved := movement.step(x, y, dir_x, dir_y, speed * step_time)
	x = moved[0]
	y = moved[1]
