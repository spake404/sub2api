//go:build unit

package service

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/stretchr/testify/require"
)

func TestMCMarketMaskEmail(t *testing.T) {
	for _, tc := range []struct{ input, want string }{
		{"a@b.cn", "*@*.cn"},
		{"€@b.cn", "*@*.cn"},
		{"∑@b.cn", "*@*.cn"},
		{"ab@qq.com", "a*@q*.com"},
		{"abc@163.com", "a**@1**.com"},
		{"john@gmail.com", "j**n@g***.com"},
		{"alice@test.com", "al***e@t***.com"},
		{"alice123@gmail.com", "al***3@g***.com"},
		{"  alice123＠gmail.com  ", "al***3@g***.com"},
		{"abc@sub.qq.com", "a**@s***.com"},
		{"foo@bar", "f**@b**"},
		{"a@b", "*@*"},
		{"山水画家@创作.中国", "山**家@创*.中国"},
		{"山水画家甲@工作室.中国", "山水***甲@工**.中国"},
		{"françois@abcd.org", "fr***s@a***.org"},
		{"🌱@b.cn", "*@*.cn"},
	} {
		got := MaskMCMarketEmail(tc.input)
		require.Equal(t, tc.want, got)
		require.NotEqual(t, strings.ReplaceAll(strings.TrimSpace(tc.input), "＠", "@"), got)
		local, domain, ok := strings.Cut(got, "@")
		require.True(t, ok)
		require.Contains(t, local, "*")
		require.Contains(t, domain, "*")
		require.Equal(t, got, SanitizeMCMarketPublicName(tc.input))
	}
	for _, input := range []string{"", "no-domain", "@handle", "missing@", "x@@y", "x＠qq-connect.invalid",
		"x@LinuxDo-Connect.INVALID", "id@oidc-connect.invalid", "x@custom-connect.invalid", "a@b.cn\nsecret"} {
		require.Empty(t, MaskMCMarketEmail(input))
	}
}

func TestMCMarketSanitizePublicName(t *testing.T) {
	for _, tc := range []struct{ raw, want string }{
		{"  \x00\r\n \t", ""},
		{"  你\x00好\n\r\t  世\u3000界  ", "你好 世 界"},
		{"@handle", "@handle"},
		{"作者 @handle", "作者 @handle"},
		{"作者 alice@qq.com", "作者 al***e@q*.com"},
		{"联系a＠b.cn", "联系*@*.cn"},
		{"a@b.cn和ab@qq.com", "*@*.cn和a*@q*.com"},
		{"作者（ab@qq.com），a@b.cn、foo＠bar", "作者（a*@q*.com），*@*.cn、f**@b**"},
		{"A <first.last+tag@test.com> B", "A <fi***g@t***.com> B"},
		{`作者 "abc"@test.com`, `作者 "a***"@t***.com`},
		{"a\x00b@qq.com", "a*@q*.com"},
		{"name@wechat-connect.invalid", ""},
		{"昵称 a@QQ-connect.INVALID  保留", "昵称 保留"},
		{strings.Repeat("山", 40), strings.Repeat("山", 40)},
		{strings.Repeat("山", 41), strings.Repeat("山", 40)},
		{strings.Repeat("山", 39) + "  abc", strings.Repeat("山", 39)},
		{strings.Repeat("a", 50) + "@example.com", "aa***a@e***.com"},
	} {
		require.Equal(t, tc.want, SanitizeMCMarketPublicName(tc.raw))
	}
}

func TestMCMarketAuthorProfileIDs(t *testing.T) {
	db, mock, err := sqlmock.New()
	require.NoError(t, err)
	defer db.Close()
	svc := NewMCMarketService(db, nil)
	ctx := context.Background()
	for _, ids := range [][]int64{nil, {}, {0, -1}} {
		profiles, err := svc.GetAuthorProfiles(ctx, ids)
		require.NoError(t, err)
		require.Equal(t, map[string]*MCMarketAuthorProfile{}, profiles)
	}
	ids := make([]int64, 200)
	for i := range ids {
		ids[i] = int64(i + 1)
	}
	_, err = svc.GetAuthorProfiles(ctx, append(ids, 201))
	var marketErr *MCMarketError
	require.ErrorAs(t, err, &marketErr)
	require.Equal(t, 400, marketErr.Status)
	require.Equal(t, "INVALID_USER_IDS", marketErr.Code)
	mock.ExpectQuery("SELECT id, COALESCE").WillReturnRows(sqlmock.NewRows([]string{"id", "username", "email"})).RowsWillBeClosed()
	profiles, err := svc.GetAuthorProfiles(ctx, append(ids, 200, 0, -3))
	require.NoError(t, err)
	require.Empty(t, profiles)

	// 流式读取失败时不返回部分数据。
	readErr := errors.New("read failed")
	mock.ExpectQuery("SELECT id, COALESCE").WillReturnRows(sqlmock.NewRows([]string{"id", "username", "email"}).
		AddRow(1, "甲", "").AddRow(2, "乙", "").RowError(1, readErr)).RowsWillBeClosed()
	profiles, err = svc.GetAuthorProfiles(ctx, []int64{1, 2})
	require.ErrorIs(t, err, readErr)
	require.Nil(t, profiles)
	require.NoError(t, mock.ExpectationsWereMet())
}
