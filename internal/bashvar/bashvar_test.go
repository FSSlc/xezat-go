package bashvar

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestParse(t *testing.T) {
	out := `declare -- PN="foo"
declare -- x=$'a\nb'
declare -a PV=([0]="1.2.3" [1]="1")
declare -a pkg_name=([0]="foo" [1]="libfoo0" [2]="two words")
declare -A z=([k]="v" ["a b"]="c" )
declare -i n="5"
declare -r R="1"
declare -ar BASH_VERSINFO=([0]="5" [1]="2")
declare -- Q="it's \"quoted\" \$HOME"
not a declaration
`
	v := Parse(out)
	assert.Equal(t, "foo", v["PN"])
	assert.Equal(t, "a\nb", v["x"])
	assert.Equal(t, []string{"1.2.3", "1"}, v["PV"])
	assert.Equal(t, []string{"foo", "libfoo0", "two words"}, v["pkg_name"])
	assert.Equal(t, map[string]string{"k": "v", "a b": "c"}, v["z"])
	assert.Equal(t, 5, v["n"])
	assert.Equal(t, "1", v["R"])
	assert.Equal(t, []string{"5", "2"}, v["BASH_VERSINFO"])
	assert.Equal(t, `it's "quoted" $HOME`, v["Q"])
	assert.Empty(t, Parse("  \n"))
}
