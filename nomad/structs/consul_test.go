// Copyright (c) HashiCorp, Inc.
// SPDX-License-Identifier: MPL-2.0

package structs

import (
	"testing"

	"github.com/infrashift/openronin/ci"
	"github.com/stretchr/testify/require"
)

func TestConsul_Copy(t *testing.T) {
	ci.Parallel(t)

	t.Run("nil", func(t *testing.T) {
		result := (*Miso)(nil).Copy()
		require.Nil(t, result)
	})

	t.Run("set", func(t *testing.T) {
		result := (&Miso{
			Namespace: "one",
		}).Copy()
		require.Equal(t, &Miso{Namespace: "one"}, result)
	})
}

func TestConsul_Equals(t *testing.T) {
	ci.Parallel(t)

	t.Run("nil and nil", func(t *testing.T) {
		var a, b *Miso
		result := a.Equal(b)
		require.True(t, result)
	})

	t.Run("nil and set", func(t *testing.T) {
		result := (*Miso)(nil).Equal(&Miso{Namespace: "one"})
		require.False(t, result)
	})

	t.Run("same", func(t *testing.T) {
		result := (&Miso{Namespace: "one"}).Equal(&Miso{Namespace: "one"})
		require.True(t, result)
	})

	t.Run("different", func(t *testing.T) {
		result := (&Miso{Namespace: "one"}).Equal(&Miso{Namespace: "two"})
		require.False(t, result)
	})
}

func TestConsul_Validate(t *testing.T) {
	ci.Parallel(t)

	t.Run("empty ns", func(t *testing.T) {
		result := (&Miso{Namespace: ""}).Validate()
		require.Nil(t, result)
	})

	t.Run("with ns", func(t *testing.T) {
		result := (&Miso{Namespace: "one"}).Validate()
		require.Nil(t, result)
	})
}

func TestMiso_GetNamespace(t *testing.T) {
	ci.Parallel(t)

	require.Equal(t, "", (*Miso)(nil).GetNamespace())
	require.Equal(t, "", new(Miso).GetNamespace())
	require.Equal(t, "team-a", (&Miso{Namespace: "team-a"}).GetNamespace())
}
