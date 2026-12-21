package scene3d

import (
	"errors"
	"math"
	"sort"
	"time"
)

// JointPose is a local translation and XYZW unit quaternion. Zero rotation means identity.
type JointPose struct {
	Offset   Vec3
	Rotation [4]float64
}
type Keyframe struct {
	At   time.Duration
	Pose []JointPose
}
type Motion struct {
	Keys []Keyframe
	Loop bool
}
type Bone struct {
	Parent      int
	InverseBind Transform
} // -1 for root
type Influence struct {
	Joint  [4]int
	Weight [4]float64
}
type Animator struct {
	Bones          []Bone
	States         map[string]Motion
	state          string
	elapsed        time.Duration
	world, palette []Transform
	pose, source   []JointPose
	fade, progress time.Duration
}

func (a *Animator) State() string { return a.state }

// Play transitions immediately. Selecting the current state preserves time.
func (a *Animator) Play(name string) error {
	motion, ok := a.States[name]
	if !ok || name == "" || len(motion.Keys) < 2 || motion.Keys[0].At != 0 || len(a.Bones) == 0 {
		return errors.New("scene3d: invalid motion")
	}
	for i, b := range a.Bones {
		if b.Parent >= i || b.Parent < -1 {
			return errors.New("scene3d: parents must precede children")
		}
	}
	for i, k := range motion.Keys {
		if len(k.Pose) != len(a.Bones) || i > 0 && motion.Keys[i-1].At >= k.At {
			return errors.New("scene3d: invalid keyframe")
		}
		for _, p := range k.Pose {
			q := p.Rotation
			if !valid(p.Offset) || q != ([4]float64{}) && !(math.Abs(dot4(q, q)-1) < .001) {
				return errors.New("scene3d: invalid joint pose")
			}
		}
	}
	if name != a.state {
		a.state = name
		a.elapsed = 0
		a.fade = 0
		a.progress = 0
	}
	return nil
}
func dot4(a, b [4]float64) float64 { return a[0]*b[0] + a[1]*b[1] + a[2]*b[2] + a[3]*b[3] }
func interpolate(a, b JointPose, t float64) JointPose {
	q, r := a.Rotation, b.Rotation
	if q == ([4]float64{}) {
		q[3] = 1
	}
	if r == ([4]float64{}) {
		r[3] = 1
	}
	sign := 1.
	if dot4(q, r) < 0 {
		sign = -1
	}
	for i := range q {
		q[i] = q[i]*(1-t) + sign*t*r[i]
	}
	n := math.Sqrt(dot4(q, q))
	for i := range q {
		q[i] /= n
	}
	return JointPose{a.Offset.Scale(1 - t).Add(b.Offset.Scale(t)), q}
}
func jointTransform(p JointPose) Transform {
	q := p.Rotation
	v := Vec3{q[0], q[1], q[2]}
	rotate := func(p Vec3) Vec3 { return p.Add(v.Cross(p).Scale(2 * q[3])).Add(v.Cross(v.Cross(p)).Scale(2)) }
	return Transform{rotate(Vec3{X: 1}), rotate(Vec3{Y: 1}), rotate(Vec3{Z: 1}), p.Offset}
}

// Advance returns a borrowed skinning palette. Keep Bones and States immutable during playback.
func (a *Animator) Advance(dt time.Duration) ([]Transform, error) {
	m := a.States[a.state]
	keys := m.Keys
	if dt < 0 || len(keys) < 2 || a.state == "" {
		return nil, errors.New("scene3d: no active animation or invalid time")
	}
	end := keys[len(keys)-1].At
	// Fade time is independent of the destination clip's loop period.
	a.progress += min(dt, a.fade-a.progress)
	if m.Loop {
		dt %= end
		if dt >= end-a.elapsed {
			a.elapsed -= end
		}
	}
	a.elapsed += min(dt, end-a.elapsed)
	j := sort.Search(len(keys)-1, func(i int) bool { return keys[i+1].At >= a.elapsed })
	prev, next := keys[j], keys[j+1]
	t := float64(a.elapsed-prev.At) / float64(next.At-prev.At)
	if len(a.world) != len(a.Bones) {
		a.world = make([]Transform, len(a.Bones))
		a.palette = make([]Transform, len(a.Bones))
		a.pose = make([]JointPose, len(a.Bones))
	}
	for i, b := range a.Bones {
		pose := interpolate(prev.Pose[i], next.Pose[i], t)
		if a.progress < a.fade {
			pose = interpolate(a.source[i], pose, float64(a.progress)/float64(a.fade))
		}
		a.pose[i] = pose
		local := jointTransform(pose)
		if b.Parent >= 0 {
			local = a.world[b.Parent].Compose(local)
		}
		a.world[i] = local
		a.palette[i] = local.Compose(b.InverseBind)
	}
	return a.palette, nil
}

// Skinner reuses its output mesh until the next Deform. The input mesh is not modified.
type Skinner struct{ out Mesh }

func (sk *Skinner) Deform(src *Mesh, weights []Influence, palette []Transform) (*Mesh, error) {
	if src == nil || src == &sk.out || len(weights) != len(src.vertices) {
		return nil, errors.New("scene3d: invalid skin")
	}
	if len(sk.out.vertices) != len(weights) {
		sk.out.vertices = make([]Vec3, len(weights))
	}
	sk.out.faces = src.faces
	for i, w := range weights {
		var v Vec3
		total := 0.
		for k, f := range w.Weight {
			if f == 0 {
				continue
			}
			j := w.Joint[k]
			if j < 0 || j >= len(palette) || f < 0 || !finite(f) {
				return nil, errors.New("scene3d: invalid joint weight")
			}
			total += f
			v = v.Add(palette[j].Apply(src.vertices[i]).Scale(f))
		}
		if total <= 0 || !finite(total) || !valid(v) {
			return nil, errors.New("scene3d: invalid skinned vertex")
		}
		sk.out.vertices[i] = v.Scale(1 / total)
	}
	return &sk.out, nil
}

// VertexCount includes unused vertices. Skin weights follow NewMesh vertex order.
func (m *Mesh) VertexCount() int { return len(m.vertices) }
