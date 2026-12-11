package gltf

import (
	"encoding/base64"
	"math"
	"strings"
	"testing"
	"testing/fstest"

	s "github.com/herlanai/omnigo/omniui/plugins/game/scene3d"
)

const doc = `{"asset":{"version":"2.0"},"scenes":[{"nodes":[0]}],
"nodes":[{"translation":[2,3,4],"children":[1]},{"mesh":0,"scale":[2,1,1],"rotation":[0,0,1,0]}],
"meshes":[{"primitives":[{"attributes":{"POSITION":0},"indices":1,"material":0}]}],
"materials":[{"pbrMetallicRoughness":{"baseColorFactor":[1,0,0,1]}}],
"buffers":[{"byteLength":54}],
"bufferViews":[{"buffer":0,"byteLength":48,"byteStride":16},{"buffer":0,"byteOffset":48,"byteLength":6}],
"accessors":[{"bufferView":0,"componentType":5126,"type":"VEC3","count":3},{"bufferView":1,"componentType":5123,"type":"SCALAR","count":3}]}`

func fixture() []byte {
	b := make([]byte, 56)
	le.PutUint32(b[16:], math.Float32bits(1))
	le.PutUint32(b[36:], math.Float32bits(1))
	le.PutUint16(b[50:], 1)
	le.PutUint16(b[52:], 2)
	return b
}
func glb(text string, data []byte) []byte {
	for len(text)%4 != 0 {
		text += " "
	}
	b := []byte("glTF")
	for _, n := range []int{2, 28 + len(text) + len(data), len(text), 0x4e4f534a} {
		b = le.AppendUint32(b, uint32(n))
	}
	b = append(b, text...)
	b = le.AppendUint32(b, uint32(len(data)))
	b = le.AppendUint32(b, 0x004e4942)
	return append(b, data...)
}
func uri(u string) []byte {
	return []byte(strings.Replace(doc, `"byteLength":54`, `"byteLength":54,"uri":"`+u+`"`, 1))
}
func TestStatic(t *testing.T) {
	data := fixture()
	check := func(m *s.Mesh, err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
		tris := m.AppendTo(nil, s.Identity())
		if len(tris) != 1 || tris[0].A != (s.Vec3{X: 2, Y: 3, Z: 4}) || tris[0].B.X != 0 || tris[0].C.Y != 2 || tris[0].Color.R != 255 || tris[0].Color.B != 0 {
			t.Fatal(tris)
		}
	}
	check(Decode(glb(doc, data)))
	check(Decode(uri("data:application/octet-stream;base64," + base64.StdEncoding.EncodeToString(data[:54]))))
	check(Load(fstest.MapFS{"models/a.gltf": {Data: uri("mesh.bin")}, "models/mesh.bin": {Data: data}}, "models/a.gltf"))
}
func TestInvalid(t *testing.T) {
	data := fixture()
	for _, c := range [][2]string{{"children\":[1]", "children\":[0]"}, {"5126", "5121"}, {"byteStride\":16", "byteStride\":8"}, {"byteOffset\":48", "byteOffset\":9223372036854775807"}, {"count\":3", "count\":999999999"}, {"scale\":[2,1,1]", "scale\":[2]"}} {
		if _, err := Decode(glb(strings.Replace(doc, c[0], c[1], 1), data)); err == nil {
			t.Fatal(c)
		}
	}
	bad := fixture()
	bad[50] = 3
	if _, err := Decode(glb(doc, bad)); err == nil {
		t.Fatal("index")
	}
	if _, err := Load(fstest.MapFS{"m/a.gltf": {Data: uri("%2e%2e/x")}, "x": {Data: data}}, "m/a.gltf"); err == nil {
		t.Fatal("parent traversal")
	}
}
func FuzzDecode(f *testing.F) {
	f.Add(glb(doc, fixture()))
	f.Add([]byte("glTF"))
	f.Add([]byte(doc))
	f.Fuzz(func(t *testing.T, b []byte) {
		if len(b) < 65536 {
			_, _ = Decode(b)
		}
	})
}
