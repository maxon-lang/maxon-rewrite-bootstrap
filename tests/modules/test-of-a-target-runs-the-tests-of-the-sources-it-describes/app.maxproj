// test: app
// expect-stdout: ok: 1 tests of
export function app() returns ExitCode
	Build.build("src")
	return 0
end 'app'
