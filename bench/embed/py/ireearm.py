# IREE arm: the ONNX f32 export imported with iree-import-onnx, compiled for llvm-cpu twice: tuned to the
# host CPU (an upper bound) and for a generic CPU of the architecture. Runs on the local-task driver with
# the task topology capped at <threads> groups.
# Usage: ireearm.py run <vmfb_dir> <iree_host_f32|iree_generic_f32> <input.ids.jsonl> <output.bin> <threads>
import os, sys
sys.path.insert(0, os.path.dirname(os.path.abspath(__file__)))
import numpy as np
import idsio

md, arm, inp, outp, th = sys.argv[2], sys.argv[3], sys.argv[4], sys.argv[5], int(sys.argv[6])
import iree.runtime as rt
rt.flags.parse_flags(f'--task_topology_max_group_count={th}')
cfg = rt.Config('local-task')
ctx = rt.SystemContext(config=cfg)
vm = rt.VmModule.mmap(cfg.vm_instance, os.path.join(md, {'iree_host_f32': 'host.vmfb', 'iree_generic_f32': 'generic.vmfb'}[arm]))
ctx.add_vm_module(vm)
# The module also exports a `$async` variant taking wait/signal fences; call the synchronous one.
fns = [f for f in vm.function_names if not f.startswith('__') and '$' not in f]
fn = ctx.modules[vm.name][fns[0]]
print('module', vm.name, 'functions', fns, flush=True)


def hidden(x):
    r = fn(x[None], np.ones((1, len(x)), np.int64))
    r = r[0] if isinstance(r, (list, tuple)) else r
    return np.asarray(r.to_host())[0]


idsio.bench(f'{arm} iree', idsio.load(inp), hidden, outp, th)
