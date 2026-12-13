//go:build js && wasm

package main

import "syscall/js"

// main registers blsRun(name, input) -> {out, err} and blsSamples() -> {name: sample}.
func main() {
	js.Global().Set("blsRun", js.FuncOf(func(_ js.Value, args []js.Value) any {
		if len(args) != 2 {
			return map[string]any{"out": "", "err": "blsRun(name, input)"}
		}
		out, err := Run(args[0].String(), args[1].String())
		if err != nil {
			return map[string]any{"out": "", "err": err.Error()}
		}
		return map[string]any{"out": out, "err": ""}
	}))
	samples := map[string]any{}
	for _, e := range Experiments() {
		samples[e.Name] = e.Sample
	}
	js.Global().Set("blsSamples", js.FuncOf(func(js.Value, []js.Value) any { return samples }))
	js.Global().Call("dispatchEvent", js.Global().Get("Event").New("bls-wasm-ready"))
	select {}
}
