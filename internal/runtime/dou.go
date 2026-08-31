package runtime

import "fmt"

func (r *Runtime) installDou() error {
	fs := r.vm.NewObject()
	if err := fs.Set("readText", r.readText); err != nil {
		return fmt.Errorf("runtime: install dou.fs.readText: %w", err)
	}
	if err := fs.Set("writeText", r.writeText); err != nil {
		return fmt.Errorf("runtime: install dou.fs.writeText: %w", err)
	}

	dou := r.vm.NewObject()
	if err := dou.Set("sleep", r.sleep); err != nil {
		return fmt.Errorf("runtime: install dou.sleep: %w", err)
	}
	if err := dou.Set("fs", fs); err != nil {
		return fmt.Errorf("runtime: install dou.fs: %w", err)
	}
	if err := r.vm.Set("dou", dou); err != nil {
		return fmt.Errorf("runtime: install dou: %w", err)
	}
	return nil
}
