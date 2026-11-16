#!/usr/bin/env python3
"""Real DHCP discover/request, Option239 download, marked-script execution/callback."""
import json,os,pathlib,secrets,socket,struct,subprocess,sys,tempfile,urllib.request
server=sys.argv[1];mac=sys.argv[2];serial=sys.argv[3];port=int(sys.argv[4])if len(sys.argv)>4 else 1067
sock=socket.socket(socket.AF_INET,socket.SOCK_DGRAM);sock.settimeout(15);xid=secrets.token_bytes(4)
request=bytearray(240);request[:4]=bytes([1,1,6,0]);request[4:8]=xid;request[28:34]=bytes.fromhex(mac.replace(':',''));request[236:240]=b'\x63\x82\x53\x63'
def exchange(kind):
 sock.sendto(request+bytes([53,1,kind,55,1,239,255]),(server,port));data,_=sock.recvfrom(4096)
 if data[4:8]!=xid:raise RuntimeError('DHCP transaction mismatch')
 options={};pos=240
 while pos<len(data):
  code=data[pos];pos+=1
  if code==255:break
  if code==0:continue
  size=data[pos];pos+=1;options[code]=data[pos:pos+size];pos+=size
 return options,data
exchange(1);options,data=exchange(3);url=options[239].decode()
headers={'CUMULUS-MGMT-MAC':mac,'CUMULUS-SERIAL':serial,'CUMULUS-MANUFACTURER':'NVIDIA','CUMULUS-VERSION':'5.16.0'}
with urllib.request.urlopen(urllib.request.Request(url,headers=headers),timeout=30)as response:script=response.read()
if b'CUMULUS-AUTOPROVISIONING'not in script:raise RuntimeError('Missing Cumulus ZTP marker')
fd,name=tempfile.mkstemp(prefix='keel-dhcp-ztp-')
try:
 with os.fdopen(fd,'wb')as f:f.write(script)
 os.chmod(name,0o700);result=subprocess.run([name]);code=result.returncode
finally:os.unlink(name)
print(json.dumps({'fixture':True,'hardware_uat':False,'dhcp_ack':options[53]==b'\x05','assigned_ip':socket.inet_ntoa(data[16:20]),'option239_received':True,'exit_code':code}))
raise SystemExit(code)
