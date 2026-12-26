"""wheel.py: what the LiteRT-LM wheel holds, sizes and the dynamic section of each library. Reads bytes, loads nothing."""
import glob, struct, zipfile
for w in glob.glob('/inputs/wheels/litert_lm_api*.whl'):
    z = zipfile.ZipFile(w)
    for i in z.infolist():
        if i.file_size > 100000: print(i.file_size, i.filename)
        b = z.read(i) if i.filename.endswith('.so') or '.so.' in i.filename else b''
        if b[:4] != b'\x7fELF': continue
        off, n, size = struct.unpack_from('<Q', b, 40)[0], *struct.unpack_from('<H', b, 60), struct.unpack_from('<H', b, 58)[0]
        sec = [struct.unpack_from('<IIQQQQIIQQ', b, off + k * size) for k in range(n)]
        for s in sec:
            if s[1] == 6:
                strings = sec[s[6]][4]
                for p in range(s[4], s[4] + s[5], 16):
                    tag, val = struct.unpack_from('<QQ', b, p)
                    if tag in (1, 14, 15, 29): print('  ', {1: 'NEEDED', 14: 'SONAME', 15: 'RPATH', 29: 'RUNPATH'}[tag],
                                                    b[strings + val:b.index(b'\0', strings + val)].decode())
