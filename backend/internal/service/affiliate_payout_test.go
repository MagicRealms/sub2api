//go:build unit

package service

import (
	"bytes"
	"image"
	"image/png"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestAffiliatePayoutValidation(t *testing.T) {
	for _, bad := range []string{"0", "-0.01", "0.0000000001", "1e2", "0.00000000", "1000000000000", "01.1", "1.", " 2", "NaN"} {
		require.False(t, validPayoutAmount(bad), bad)
	}
	for _, good := range []string{"100", "1.01", "0.00000001", "999999999999.99999999"} {
		require.True(t, validPayoutAmount(good), good)
	}
	for _, b := range [][]byte{nil, []byte("<svg></svg>"), make([]byte, MaxPayoutCodeBytes+1)} {
		_, err := sanitizePayoutCode(bytes.NewReader(b))
		require.ErrorIs(t, err, ErrPayoutCode)
	}
	var img bytes.Buffer
	require.NoError(t, png.Encode(&img, image.NewGray(image.Rect(0, 0, 96, 96))))
	got, err := sanitizePayoutCode(bytes.NewReader(append(img.Bytes(), []byte("discard")...)))
	require.NoError(t, err)
	require.Equal(t, img.Bytes(), got)
	require.Equal(t, "12***89@qq.com", maskEmail("123456789@QQ.com"))
	require.Equal(t, "12***45@qq.com", maskEmail("12345@qq.com"))
	require.NotEqual(t, "1234@qq.com", maskEmail("1234@qq.com"))
	require.NotEqual(t, "ab***cd@qq.com", maskEmail("ab1234cd@qq.com"))
}
