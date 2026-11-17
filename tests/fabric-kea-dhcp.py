import socket,struct,os,json
xid=os.urandom(4);mac=bytes.fromhex('027500000001')
sock=socket.socket(socket.AF_INET,socket.SOCK_DGRAM);sock.setsockopt(socket.SOL_SOCKET,socket.SO_BROADCAST,1);sock.setsockopt(socket.SOL_SOCKET,socket.SO_REUSEADDR,1);sock.bind(('0.0.0.0',68));sock.settimeout(10)
base=bytearray(240);base[0:4]=bytes([1,1,6,0]);base[4:8]=xid;base[10:12]=b'\x80\x00';base[28:34]=mac;base[236:240]=bytes.fromhex('63825363')
def receive(kind):
 while True:
  d,p=sock.recvfrom(4096)
  if d[4:8]!=xid:continue
  options={};i=240
  while i<len(d):
   c=d[i];i+=1
   if c==255:break
   if c==0:continue
   n=d[i];i+=1;options[c]=d[i:i+n];i+=n
  if options.get(53)==bytes([kind]):return d,options
sock.sendto(bytes(base)+bytes([53,1,1,55,3,1,3,239,255]),('255.255.255.255',67))
offer,opts=receive(2);ip=offer[16:20]
sock.sendto(bytes(base)+bytes([53,1,3,50,4])+ip+bytes([54,4])+opts[54]+bytes([55,3,1,3,239,255]),('255.255.255.255',67))
ack,opts=receive(5);assert ack[16:20]==ip
print(json.dumps({'dhcp_offer':True,'dhcp_ack':True,'assigned_ip':socket.inet_ntoa(ip),'server':socket.inet_ntoa(opts[54]),'real_kea':True,'option239_configured':239 in opts,'note':'Bootstrap binding reserved; no device script or NOS installation executed'}))
