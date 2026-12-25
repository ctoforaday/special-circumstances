# feov-embed's refused models

`TestEveryRefusedModelNamesItsReason` starts the built `feov-embed` on each file here, with the
file's own sha256 as the pin so the helper's check of its model's bytes passes, and holds it to
refusing at startup, before its handshake, naming the one property the file breaks
(plans/feov-embed-litert.md §III.B.8). `SHA256SUMS` beside this file holds
each file's sha256, and the test refuses a file that differs from it or is not listed.

Every file but `truncated.tflite` is a toy model of a few layers, written by
`native/feov-embed/convert/fixtures.py` inside the model workflow's gVisor container, in the run
that also converted the released model: `model-gte-small-litert.yml` run 50528808633, commit
`8d7ef23b27b7f192a846a4fd83d186768866b802`, artifact `refused-fixtures-a`, copied unchanged.
`truncated.tflite` is that run's `dup-length.tflite` cut to its first 2048 bytes (`head -c 2048`),
which the verifying load refuses.

These files come from inside the conversion container and are parsed outside it, by the helper
under test, so they carry the crafted-file residue the plan accepts (X1): no install loads them,
and they ship in the plugin as inert test data.
