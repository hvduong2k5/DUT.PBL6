from pathlib import Path

# Insert a test hook into the disposable copy of each candidate's own fixture.
path = Path("services/order-service/internal/transport/care_return_context_integration_test.go")
src = path.read_text()
anchor = "registerCareOwnership(router, s)"
assert src.count(anchor) == 1
hook = r"""
    if os.Getenv("STAGE") != "" {
        t.Setenv("ORDER_CARE_CALLER_TOKEN", strings.Repeat("v",32))
        h := Handler(s)
        server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter,r *http.Request){
            res:=httptest.NewRecorder()
            h.ServeHTTP(res,r)
            want:=200
            if os.Getenv("STAGE")=="baseline" { want=404 }
            if res.Code!=want { t.Errorf("Order returned %d, want %d",res.Code,want) }
            w.Header().Set("Content-Type","application/json")
            w.WriteHeader(res.Code)
            _,_=w.Write(res.Body.Bytes())
        }))
        defer server.Close()
        cmd:=osexec.CommandContext(ctx, "go","test","-count=1","-v","-run","^TestOrderRollbackProof$","./internal/repository/postgres")
        cmd.Dir="../../../care-service"
        cmd.Env=append(os.Environ(),"PROOF_URL="+server.URL,"PROOF_OWNER="+principal,"PROOF_ORDER="+input.OrderID,"FIRST_LINE="+input.Items[0].LineID,"SECOND_LINE="+input.Items[1].LineID)
        output,err:=cmd.CombinedOutput()
        t.Log(string(output))
        if err!=nil || !bytes.Contains(output,[]byte("--- PASS: TestOrderRollbackProof ")) { t.Fatal("Care proof failed or skipped") }
        return
    }
"""
path.write_text(src.replace(anchor,anchor+"\n"+hook))
