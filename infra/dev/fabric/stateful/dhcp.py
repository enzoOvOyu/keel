#!/usr/bin/env python3
"""Isolated DHCP wire-protocol fixture (UDP1067), not a production DHCP service."""
import json,pathlib,socket,struct
sock=socket.socket(socket.AF_INET,socket.SOCK_DGRAM);sock.bind(('0.0.0.0',1067))
while True:
 data,peer=sock.recvfrom(4096)
 if len(data)<240 or data[236:240]!=b'\x63\x82\x53\x63':continue
 mac=':'.join('%02x'%b for b in data[28:34]);entries=json.loads(pathlib.Path('/fixtures/manifest.json').read_text());entry=entries.get(mac)
 if not entry:continue
 options={};pos=240
 while pos<len(data):
  code=data[pos];pos+=1
  if code==255:break
  if code==0:continue
  size=data[pos];pos+=1;options[code]=data[pos:pos+size];pos+=size
 kind=options.get(53,b'\x01');reply=bytearray(data[:240]);reply[0]=2;reply[16:20]=socket.inet_aton(entry['ip']);reply[20:24]=socket.inet_aton('192.0.2.1')
 url=entry['url'].encode()
 if len(url)>255:continue
 reply+=bytes([53,1,2 if kind==b'\x01' else 5,54,4])+socket.inet_aton('192.0.2.1')+bytes([51,4])+struct.pack('!I',3600)+bytes([239,len(url)])+url+b'\xff'
 sock.sendto(reply,peer)
