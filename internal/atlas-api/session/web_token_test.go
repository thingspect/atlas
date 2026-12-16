//go:build !integration

package session

import (
	"crypto/rand"
	"encoding/base64"
	"fmt"
	"testing"
	"time"
	"uuid"

	"github.com/stretchr/testify/require"
	"github.com/thingspect/atlas/internal/atlas-api/auth"
	"github.com/thingspect/atlas/pkg/test/random"
	"github.com/thingspect/atlas/proto/go/token"
	"github.com/thingspect/proto/go/api"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/timestamppb"
)

func TestGenerateWebToken(t *testing.T) {
	t.Parallel()

	key := make([]byte, 32)
	_, err := rand.Read(key)
	require.NoError(t, err)

	tests := []struct {
		inpKey    []byte
		inpUserID string
		inpOrgID  string
		resMinLen int
		err       string
	}{
		{
			key, uuid.NewV7().String(), uuid.NewV7().String(), 90, "",
		},
		{
			key, random.String(10), uuid.NewV7().String(), 0,
			"invalid uuid",
		},
		{
			key, uuid.NewV7().String(), random.String(10), 0,
			"invalid uuid",
		},
		{
			[]byte{},
			uuid.NewV7().String(), uuid.NewV7().String(), 0,
			auth.ErrKeyLength.Error(),
		},
	}

	for _, test := range tests {
		t.Run(fmt.Sprintf("Can generate %+v", test), func(t *testing.T) {
			t.Parallel()

			res, exp, err := GenerateWebToken(test.inpKey, api.User_builder{
				Id: test.inpUserID, OrgId: test.inpOrgID,
				Role: api.Role_BUILDER,
			}.Build())
			t.Logf("res, exp, err: %v, %+v, %#v", res, exp, err)
			require.GreaterOrEqual(t, len(res), test.resMinLen)
			if exp != nil {
				require.WithinDuration(t, time.Now().Add(WebTokenExp*time.Second),
					exp.AsTime(), 2*time.Second)
			}
			if test.err == "" {
				require.NoError(t, err)
			} else {
				require.EqualError(t, err, test.err)
			}
		})
	}
}

func TestGenerateKeyToken(t *testing.T) {
	t.Parallel()

	key := make([]byte, 32)
	_, err := rand.Read(key)
	require.NoError(t, err)

	tests := []struct {
		inpKey    []byte
		inpKeyID  string
		inpOrgID  string
		resMinLen int
		err       string
	}{
		{
			key, uuid.NewV7().String(), uuid.NewV7().String(), 80, "",
		},
		{
			key, random.String(10), uuid.NewV7().String(), 0,
			"invalid uuid",
		},
		{
			key, uuid.NewV7().String(), random.String(10), 0,
			"invalid uuid",
		},
		{
			[]byte{},
			uuid.NewV7().String(), uuid.NewV7().String(), 0,
			auth.ErrKeyLength.Error(),
		},
	}

	for _, test := range tests {
		t.Run(fmt.Sprintf("Can generate %+v", test), func(t *testing.T) {
			t.Parallel()

			res, err := GenerateKeyToken(test.inpKey, test.inpKeyID,
				test.inpOrgID, api.Role_BUILDER)
			t.Logf("res, err: %v, %#v", res, err)
			require.GreaterOrEqual(t, len(res), test.resMinLen)
			if test.err == "" {
				require.NoError(t, err)
			} else {
				require.EqualError(t, err, test.err)
			}
		})
	}
}

func TestValidateWebToken(t *testing.T) {
	t.Parallel()

	key := make([]byte, 32)
	_, err := rand.Read(key)
	require.NoError(t, err)

	badCipher, err := auth.Encrypt(key, []byte{0x00})
	require.NoError(t, err)

	oldToken := &token.Web{}
	oldToken.SetExpiresAt(timestamppb.New(time.Now().Add(-2 * WebTokenExp *
		time.Second)))
	bOldToken, err := proto.Marshal(oldToken)
	require.NoError(t, err)
	eOldToken, err := auth.Encrypt(key, bOldToken)
	require.NoError(t, err)

	missToken := &token.Web{}
	missToken.SetExpiresAt(timestamppb.New(time.Now().Add(WebTokenExp *
		time.Second)))
	bMissToken, err := proto.Marshal(missToken)
	require.NoError(t, err)
	eMissToken, err := auth.Encrypt(key, bMissToken)
	require.NoError(t, err)

	tests := []struct {
		inpKey         []byte
		inpCiphertoken string
		err            string
	}{
		{
			key, "", "",
		},
		{
			key, "...", "illegal base64 data at input byte 0",
		},
		{
			key, random.String(10), "auth: malformed ciphertext",
		},
		{
			key, base64.RawStdEncoding.EncodeToString(badCipher),
			"cannot parse invalid wire-format data",
		},
		{
			key, base64.RawStdEncoding.EncodeToString(eOldToken),
			errWebTokenExp.Error(),
		},
		{
			key, base64.RawStdEncoding.EncodeToString(eMissToken),
			errWebTokenNoUserKey.Error(),
		},
	}

	for _, test := range tests {
		t.Run(fmt.Sprintf("Can validate %+v", test), func(t *testing.T) {
			t.Parallel()

			user := random.User("webtoken", uuid.NewV7().String())
			resGen, exp, err := GenerateWebToken(test.inpKey, user)
			t.Logf("resGen, exp, err: %v, %v, %v", resGen, exp, err)
			require.NoError(t, err)

			var resVal *Session
			if test.inpCiphertoken == "" {
				resVal, err = ValidateWebToken(test.inpKey, resGen)
			} else {
				resVal, err = ValidateWebToken(test.inpKey,
					test.inpCiphertoken)
			}
			t.Logf("resVal, err: %+v, %v", resVal, err)
			if resVal != nil {
				require.Equal(t, user.GetId(), resVal.UserID)
				require.Empty(t, resVal.KeyID)
				require.Equal(t, user.GetOrgId(), resVal.OrgID)
				require.Equal(t, user.GetRole(), resVal.Role)
				require.NotEmpty(t, resVal.TraceID)
			}
			if test.err == "" {
				require.NoError(t, err)
			} else {
				require.Contains(t, err.Error(), test.err)
			}
		})
	}
}

func TestValidateKeyToken(t *testing.T) {
	t.Parallel()

	key := make([]byte, 32)
	_, err := rand.Read(key)
	require.NoError(t, err)

	badCipher, err := auth.Encrypt(key, []byte{0x00})
	require.NoError(t, err)

	tests := []struct {
		inpKey         []byte
		inpCiphertoken string
		err            string
	}{
		{
			key, "", "",
		},
		{
			key, "...", "illegal base64 data at input byte 0",
		},
		{
			key, random.String(10), "auth: malformed ciphertext",
		},
		{
			key, base64.RawStdEncoding.EncodeToString(badCipher),
			"cannot parse invalid wire-format data",
		},
	}

	for _, test := range tests {
		t.Run(fmt.Sprintf("Can validate %+v", test), func(t *testing.T) {
			t.Parallel()

			keyID := uuid.NewV7().String()
			user := random.User("keytoken", uuid.NewV7().String())

			resGen, err := GenerateKeyToken(test.inpKey, keyID, user.GetOrgId(),
				user.GetRole())
			t.Logf("resGen, err: %v, %v", resGen, err)
			require.NoError(t, err)

			var resVal *Session
			if test.inpCiphertoken == "" {
				resVal, err = ValidateWebToken(test.inpKey, resGen)
			} else {
				resVal, err = ValidateWebToken(test.inpKey,
					test.inpCiphertoken)
			}
			t.Logf("resVal, err: %+v, %v", resVal, err)
			if resVal != nil {
				require.Empty(t, resVal.UserID)
				require.Equal(t, keyID, resVal.KeyID)
				require.Equal(t, user.GetOrgId(), resVal.OrgID)
				require.Equal(t, user.GetRole(), resVal.Role)
				require.NotEmpty(t, resVal.TraceID)
			}
			if test.err == "" {
				require.NoError(t, err)
			} else {
				require.Contains(t, err.Error(), test.err)
			}
		})
	}
}
