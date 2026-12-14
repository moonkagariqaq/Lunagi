/* Offline test oracle. Link against ESurfingClient-CVersion 5a60652. */
#include "cipher/CipherInterface.h"
#include "cipher/KeyData.h"
#include <stdio.h>
#include <fcntl.h>
#include <io.h>
int main(int argc, char **argv) {
    char data[16384];
    _setmode(_fileno(stdin),_O_BINARY);
    _setmode(_fileno(stdout),_O_BINARY);
    size_t n=fread(data,1,sizeof data,stdin);
    if(argc!=2||!n||n==sizeof data)return 1;
    data[n]=0;
    cipher_interface_t *c=create_tea_triple_ecb_cipher(key_0A4E0BB5_A13D_4FB1_A5C5_D78F1D92CE64);
    if(!c)return 2;
    char *s=argv[1][0]=='e'?c->encrypt(c,data):c->decrypt(c,data);
    if(!s)return 3;
    fputs(s,stdout);
    free(s);
    c->destroy(c);
    return 0;
}
