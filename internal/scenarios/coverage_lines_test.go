package scenarios

import (
	"fmt"
	"strings"

	"github.com/abahmed/kwatch/internal/scorecard"
)

// coverageLines split the coverage line above into the two questions it
// mixes: whether an outside cause was found when one existed, and what
// is told when the failing object is the root itself. The overall
// number stays on its own line so the history stays comparable. The
// class-level causes and the object's own failing conditions are never
// merged into the answered count: each has a line of its own.
func coverageLines(c scorecard.Coverage) string {
	up := c.UpstreamCases()
	var out strings.Builder
	fmt.Fprintf(&out, "Upstream cause found: %d of %d root cases whose "+
		"root is not the failing object itself (%.1f%%); the other %d "+
		"hedged, were unconfirmed or had none.\n", c.Answered, up,
		c.UpstreamPercent(), up-c.Answered)
	fmt.Fprintf(&out, "Self-rooted (the failing object is the root, no "+
		"cause outside it): %d cases (%.1f%% of root cases); %d give a "+
		"concrete failure in their own message.\n", c.Self,
		c.SelfPercent(), c.SelfConcrete)
	fmt.Fprintf(&out, "Object's own failing condition stated (no \"cause "+
		"not found\" sentence, not counted as answered): %d cases.\n",
		c.StatesState)
	fmt.Fprintf(&out, "Class-level cause stated (\"Likely cause: a kind of "+
		"cause\", not counted as answered): %d cases; answered plus "+
		"class-level %.1f%%.\n", c.ClassStated,
		c.CoverageWithClassPercent())
	return out.String()
}
