"""Replay only the original upstream scheduler function as source, never the released EXE.
Usage: python upstream_run.py path/to/xxmod/EsurfingGo/client.go
Pinned repository c25e908. No real transport, user, ticket, authenticator or runtime download."""
from pathlib import Path
import os,subprocess,sys,tempfile,hashlib
P=Path
core=P(sys.argv[1]).read_text()
assert hashlib.sha256(P(sys.argv[1]).read_bytes()).hexdigest()=='4af6e53b370cd706d3b0612589e96cba7b93d4385eb832ebf950ae914417949a'
run=core[core.index('func (c *Client) Run() {'):core.index('func (c *Client) authorization()')]
run=run.replace('time.Now()', 'c.clock').replace('time.Sleep(', 'c.sleep(')
fixture='''package main
import("errors";"fmt";"io";"log";"strconv";"time")
type states struct{owner *Client; logged bool}
func(s *states)IsRunning()bool{return s.owner.clock.Before(s.owner.until)}
func(s *states)IsLogged()bool{return s.logged}
func(s *states)SetLogged(b bool){s.logged=b}
func(s *states)GetTicket()string{return ""}
func(s *states)SetAuthURL(string){}
func(s *states)SetTicketURL(string){}
func(s *states)SetUserIP(string){}
func(s *states)SetAcIP(string){}
func(s *states)SetSchoolID(string){}
func(s *states)SetDomain(string){}
func(s *states)SetArea(string){}
func(s *states)SetExtraCfgURL(string){}
type status struct{ Status int; AuthURL,TicketURL,UserIP,AcIP,SchoolID,Domain,Area,ExtraCfgURL string }
var network=struct{StatusSuccess,StatusRequireAuthorization,StatusRequestError int; DetectConfigWithClient func(int,*states,bool) status}{0,1,2,func(_ int,s *states,_ bool)status{s.owner.probes++;return status{Status:0}}}
type Client struct{states *states; clock,until time.Time; statusChanged bool; keepRetry string; tick int64; lastStatus,httpClient,logins,beats,probes,sleeps int; loseFirst bool}
func(c *Client)sleep(d time.Duration){c.sleeps++;c.clock=c.clock.Add(d)}
func(c *Client)heartbeat(string)error{c.beats++;if c.loseFirst&&c.beats==1{return errors.New("synthetic temporary transport error")};return nil}
func(c *Client)authorization(){c.logins++}
func main(){log.SetOutput(io.Discard)
 for _,x:=range []struct{name string;owned,firstFail bool}{{"external-public",false,false},{"owned-one-transient",true,true},{"owned-healthy",true,false}} {
  start:=time.Unix(1000,0);c:=&Client{clock:start,until:start.Add(120*time.Second),keepRetry:"20",tick:start.UnixMilli(),loseFirst:x.firstFail}
  c.states=&states{owner:c,logged:x.owned};c.Run()
  fmt.Printf("%s 120s: owned_after=%t heartbeat_attempts=%d config_probes=%d login_calls=%d timed_sleeps=%d\\n",x.name,c.states.logged,c.beats,c.probes,c.logins,c.sleeps)
  if x.firstFail && (c.states.logged||c.beats!=1||c.probes!=100)||!x.owned&&c.probes!=120||c.logins!=0{panic("unexpected script path")}
 }}
'''
with tempfile.TemporaryDirectory() as tmp:
 root=P(tmp);(root/'main.go').write_text(fixture+run)
 subprocess.run(['go','run','main.go'],cwd=root,env=dict(os.environ,GOPROXY='off',GOTOOLCHAIN='local'),check=True)
