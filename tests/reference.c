#include "cipher/CipherInterface.h"
#include "cipher/KeyData.h"
#include <stdio.h>
int main(void){
 cipher_interface_t *p[2]={
 create_aes_cbc_cipher(key1_CAFBCBAD_B6E7_4CAB_8A67_14D39F00CE1E,key2_CAFBCBAD_B6E7_4CAB_8A67_14D39F00CE1E,iv1_CAFBCBAD_B6E7_4CAB_8A67_14D39F00CE1E),
 create_aes_double_cbc_cipher(key_0E045477_EF58_46D8_BEE5_8D9D577C91F3,iv_0E045477_EF58_46D8_BEE5_8D9D577C91F3)};
 const char *cases[]={"A","123456789012345","1234567890123456","12345678901234567","<response><ticket>demo&amp;one</ticket></response>","<request><host-name>月光</host-name></request>"};
 for(int i=0;i<2;i++){
 if(!p[i])return 1;
 for(int j=0;j<6;j++){
 char *hex=p[i]->encrypt(p[i],cases[j]);if(!hex)return 2;
 char *raw=p[i]->decrypt(p[i],hex);if(!raw||strcmp(raw,cases[j]))return 3;
 printf("%d\t%s\t%s\n",i,cases[j],hex);
 free(raw);free(hex);}
 p[i]->destroy(p[i]);}
 return 0;
}

