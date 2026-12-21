// SPDX-License-Identifier: Apache-2.0

package processmanager

import (
	"testing"

	"github.com/stretchr/testify/require"
)

func TestParseProcPPID(t *testing.T) {
	for _, value := range []string{"123 (worker) S 42 0", "123 (name with spaces ) and parentheses)) Z 42 0"} {
		parent, ok := parseProcPPID(value)
		require.True(t, ok)
		require.Equal(t, 42, parent)
	}
	for _, value := range []string{"broken", "1 (x) Z", "1 (x) Z not-a-pid"} {
		_, ok := parseProcPPID(value)
		require.False(t, ok)
	}
}
