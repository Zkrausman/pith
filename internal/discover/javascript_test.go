package discover

import (
	"slices"
	"testing"
)

func TestStaticCommands(t *testing.T) {
	for input, want := range map[string][]string{
		`text(await tools.exec_command({cmd:"git diff", yield_time_ms:200}))`:                                                 {"git diff"},
		`text(await tools.exec_command({'cmd':'git status'}));text(await tools.exec_command({"cmd":"ls"}))`:                   {"git status", "ls"},
		"const cmd=`rg 'abc' .`; text(await tools.exec_command({cmd}))":                                                       {"rg 'abc' ."},
		`const a='cargo '; text(await Promise.all([tools.exec_command({cmd:(a+'test')}),tools.exec_command({cmd:'cat x'})]))`: {"cargo test", "cat x"},
		`/* tools.exec_command({cmd:'fake'}) */ const x="tools.exec_command({cmd:'fake'})";`:                                  nil,
		`const x=tools.exec_command({cmd:load("key")}); text(await x); text(await tools.exec_command({cmd:"git status"}))`:    {"", "git status"},
		`await tools.exec_command({cmd:"ls",...opts})`:                                                                        {""},
		`await tools.exec_command({cmd:"ls",cmd:"other"})`:                                                                    {""},
		`await tools.exec_command({cmd:"ls",[expr]:x})`:                                                                       {""},
		"await tools.exec_command({cmd:`git ${name}`})":                                                                       {""},
		`await tools.exec_command({cmd:"printf \"foo\"\nls"})`:                                                                {"printf \"foo\"\nls"},
		`if(false) await tools.exec_command({cmd:"git status"})`:                                                              nil,
		`async function never(){await tools.exec_command({cmd:"ls"})}`:                                                        nil,
		`for(let i=0;i<3;i++) await tools.exec_command({cmd:"ls"})`:                                                           nil,
		`broken tools.exec_command(`:                                                                                          nil,
	} {
		var got []string
		for _, s := range commandsJS(input) {
			got = append(got, s.command)
		}
		if !slices.Equal(got, want) {
			t.Errorf("%q => %#v, want %#v", input, got, want)
		}
	}
}

func TestResultOrderAndFidelity(t *testing.T) {
	const pair = "const [a,b]=await Promise.all([tools.exec_command({cmd:'ls'}),tools.exec_command({cmd:'git diff'})]); "
	slots := commandsJS(pair + "text(b);text(a.output)")
	if len(slots) != 2 || slots[0].command != "git diff" || slots[1].command != "ls" || !slots[1].plain {
		t.Fatal(slots)
	}
	for _, input := range []string{pair + "text(a);text(a)", pair + "text(b)", pair + "text(a.output.slice(5));text(b)", pair + "text('status');text(b)"} {
		if len(commandsJS(input)) != 0 {
			t.Errorf("ambiguous output %s", input)
		}
	}
}
