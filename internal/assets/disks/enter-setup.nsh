@echo -off
fs0:
if exist done.txt then
  goto end
endif
echo done > done.txt
setvar OsIndications -guid 8be4df61-93ca-11d2-aa0d-00e098032b8c -nv -rt -bs =0100000000000000
reset
:end
