// SPDX-License-Identifier: MPL-2.0

package nomad

import (
	"testing"
	"time"

	"github.com/infrashift/openronin/ci"
	"github.com/infrashift/openronin/nomad/mock"
	"github.com/infrashift/openronin/nomad/structs"
	"github.com/infrashift/openronin/testutil"
	"github.com/shoenig/test/must"
	"github.com/shoenig/test/wait"
)

// TestEncrypter_SignClaims_WaitsForKey makes sure that SignClaims signs with
// the active key when the key arrives in the keyring during the wait. An old
// bug did not stop the wait when the key arrived. After the timeout it
// returned an empty token and no error.
func TestEncrypter_SignClaims_WaitsForKey(t *testing.T) {
	ci.Parallel(t)

	srv, shutdown := TestServer(t, func(c *Config) {
		c.NumSchedulers = 0
	})
	t.Cleanup(shutdown)
	testutil.WaitForLeader(t, srv.RPC)
	store := srv.fsm.State()

	// Wait for the first key of the leader, so it does not replace the
	// key of this test.
	must.Wait(t, wait.InitialSuccess(
		wait.BoolFunc(func() bool {
			meta, err := store.GetActiveRootKeyMeta(nil)
			return err == nil && meta != nil
		}),
		wait.Timeout(10*time.Second),
		wait.Gap(50*time.Millisecond),
	))

	// Make a new active key in the state store, but do not give it to the
	// encrypter yet. This is the state right after a key rotation on a
	// new leader.
	key, err := structs.NewRootKey(structs.EncryptionAlgorithmAES256GCM)
	must.NoError(t, err)
	key.Meta.SetActive()
	index, err := store.LatestIndex()
	must.NoError(t, err)
	must.NoError(t, store.UpsertRootKeyMeta(index+1, key.Meta))

	added := make(chan error, 1)
	go func() {
		time.Sleep(200 * time.Millisecond)
		added <- srv.encrypter.AddKey(key)
	}()

	claim := mock.Alloc().ToTaskIdentityClaims(nil, "web")
	start := time.Now()
	token, keyID, err := srv.encrypter.SignClaims(claim)
	elapsed := time.Since(start)

	must.NoError(t, <-added)
	must.NoError(t, err)
	must.NotEq(t, "", token, must.Sprint("SignClaims returned an empty token"))
	must.Eq(t, key.Meta.KeyID, keyID)
	must.Less(t, 4*time.Second, elapsed, must.Sprint("SignClaims did not stop the wait when the key arrived"))
}
