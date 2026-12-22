@echo -off
fs0:
if exist stage3.txt then
  goto end
endif
if exist stage2.txt then
  dmpstore NvTest -guid 6f1d2b3c-4a5e-4f60-8a7b-9c0d1e2f3a4b >a after.txt
  echo NVTEST-DONE >a stage3.txt
  goto end
endif
setvar NvTest -guid 6f1d2b3c-4a5e-4f60-8a7b-9c0d1e2f3a4b -nv -bs -rt =a5a55a5a
dmpstore NvTest -guid 6f1d2b3c-4a5e-4f60-8a7b-9c0d1e2f3a4b >a before.txt
echo NVTEST-STAGE2 >a stage2.txt
reset
:end
