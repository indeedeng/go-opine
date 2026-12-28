package gotest

import (
	"bytes"
	"os"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

func Test_P_errorLessThanOne(t *testing.T) {
	tested := P(0)
	require.Error(t, tested(&options{}))
}

func Test_Run_noOptions(t *testing.T) {
	popd := pushd(t, "testdata")
	defer popd()
	require.NoError(t, Run())
}

func Test_Run_allOptions(t *testing.T) {
	const (
		expectedTestOutput    = "Test_Some_test"
		expectedPackage       = "oss.indeed.com/go/go-opine/internal/gotest/testdata"
		expectedPackageOutput = "ok  	" + expectedPackage
	)

	popd := pushd(t, "testdata")
	defer popd()

	f, err := os.CreateTemp("", "go-opine-gotest.")
	require.NoError(t, err)
	covPath := f.Name()
	require.NoError(t, f.Close())

	var (
		quietOutputBuf   bytes.Buffer
		verboseOutputBuf bytes.Buffer
	)
	err = Run(
		Race(),
		CoverProfile(covPath),
		CoverPkg("./..."),
		CoverMode("atomic"),
		P(1),
		QuietOutput(&quietOutputBuf),
		VerboseOutput(&verboseOutputBuf),
	)
	require.NoError(t, err)
	var (
		quietOutput   = quietOutputBuf.String()
		verboseOutput = verboseOutputBuf.String()
	)
	require.NotContains(t, quietOutput, expectedTestOutput)
	require.Contains(t, verboseOutput, expectedTestOutput)
	require.Contains(t, quietOutput, expectedPackageOutput)
	require.Contains(t, verboseOutput, expectedPackageOutput)

	cov, err := os.ReadFile(covPath)
	require.NoError(t, err)
	require.Contains(t, string(cov), expectedPackage)
}

func Test_Run_fail(t *testing.T) {
	const failTestEnv = "GOTEST_FAIL"
	require.NoError(t, os.Setenv(failTestEnv, "1"))
	defer func() {
		require.NoError(t, os.Unsetenv(failTestEnv))
	}()
	popd := pushd(t, "testdata")
	defer popd()
	err := Run()
	require.Error(t, err)
}

func Test_parseGoTestJSONOutput_parseError(t *testing.T) {
	err := parseGoTestJSONOutput(strings.NewReader("NOT JSON!"), resultAccepterFunc(func(result) error { return nil }))
	require.Error(t, err)
}

func Test_parseGoTestJSONOutput_unconsumedEvents(t *testing.T) {
	const eventJSON = `{"Time":"2019-09-26T13:27:17.563229183Z","Action":"output","Package":"oss.indeed.com/go/go-opine/internal/cmd","Test":"Test_testCmd_impl","Output":"--- PASS: Test_testCmd_impl (1.93s)\n"}`
	var results []result
	err := parseGoTestJSONOutput(strings.NewReader(eventJSON), resultAccepterFunc(func(res result) error {
		results = append(results, res)
		return nil
	}))
	require.NoError(t, err)
	// A test with no terminal event (e.g. it called os.Exit) is flushed
	// as a failure instead of being dropped.
	require.Len(t, results, 1)
	require.Equal(t, "fail", results[0].Outcome)
	require.Equal(t, "Test_testCmd_impl", results[0].Key.Test)
}

func Test_parseGoTestJSONOutput_unconsumedResults(t *testing.T) {
	const eventJSON = `{"Time":"2019-09-26T13:27:17.56324465Z","Action":"pass","Package":"oss.indeed.com/go/go-opine/internal/cmd","Test":"Test_testCmd_impl","Elapsed":1.93}`
	var results []result
	err := parseGoTestJSONOutput(strings.NewReader(eventJSON), resultAccepterFunc(func(res result) error {
		results = append(results, res)
		return nil
	}))
	require.NoError(t, err)
	require.Len(t, results, 1)
	require.Equal(t, "pass", results[0].Outcome)
}

// Test_parseGoTestJSONOutput_testCallsOsExit reproduces
// https://github.com/indeedeng/go-opine/issues/2: when a test calls
// os.Exit, the test binary terminates without emitting a terminal
// event for the test, while the package still gets a fail event.
// The test must be reported (as a failure), not dropped with a
// "not all events were consumed" error.
func Test_parseGoTestJSONOutput_testCallsOsExit(t *testing.T) {
	const eventJSON = `{"Time":"2026-12-28T12:06:43.587478738Z","Action":"start","Package":"scratch"}
{"Time":"2026-12-28T12:06:43.589225153Z","Action":"run","Package":"scratch","Test":"Test_exits"}
{"Time":"2026-12-28T12:06:43.589239Z","Action":"output","Package":"scratch","Test":"Test_exits","Output":"=== RUN   Test_exits\n"}
{"Time":"2026-12-28T12:06:43.589252743Z","Action":"output","Package":"scratch","Test":"Test_exits","Output":"    exit_test.go:10: Test\n"}
{"Time":"2026-12-28T12:06:43.589408482Z","Action":"output","Package":"scratch","Output":"FAIL\tscratch\t0.002s\n"}
{"Time":"2026-12-28T12:06:43.589421409Z","Action":"fail","Package":"scratch","Elapsed":0.002}`
	var results []result
	err := parseGoTestJSONOutput(strings.NewReader(eventJSON), resultAccepterFunc(func(res result) error {
		results = append(results, res)
		return nil
	}))
	require.NoError(t, err)
	require.Len(t, results, 2)
	byKey := make(map[resultKey]result, len(results))
	for _, res := range results {
		byKey[res.Key] = res
	}
	// The package result is forwarded during Parse; the aborted
	// test is flushed afterwards, so order is not significant.
	testRes, ok := byKey[resultKey{Package: "scratch", Test: "Test_exits"}]
	require.True(t, ok, "expected a result for Test_exits, got %#v", results)
	require.Equal(t, "fail", testRes.Outcome)
	require.Contains(t, testRes.Output, "exit_test.go:10: Test")
	pkgRes, ok := byKey[resultKey{Package: "scratch"}]
	require.True(t, ok, "expected a package result, got %#v", results)
	require.Equal(t, "fail", pkgRes.Outcome)
}

func pushd(t *testing.T, path string) func() {
	prev, err := os.Getwd()
	require.NoError(t, err)
	require.NoError(t, os.Chdir(path))
	return func() {
		require.NoError(t, os.Chdir(prev))
	}
}
