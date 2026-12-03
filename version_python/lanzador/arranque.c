/*
 * Arranque de FlashClicker: un programa compilado mínimo para que el gestor de
 * archivos lo abra con doble clic (no ejecuta scripts). Detrás de este binario
 * va pegado el zip con el código Python; el Python del sistema sabe ejecutar
 * un fichero así porque busca el índice del zip al final del fichero.
 */
#include <limits.h>
#include <stdio.h>
#include <unistd.h>

int main(int argc, char **argv) {
    char self[PATH_MAX];
    ssize_t n = readlink("/proc/self/exe", self, sizeof self - 1);
    if (n < 0) {
        perror("FlashClicker");
        return 1;
    }
    self[n] = '\0';

    char *args[argc + 2];
    args[0] = "python3";
    args[1] = self;
    for (int i = 1; i < argc; i++)
        args[i + 1] = argv[i];
    args[argc + 1] = NULL;

    execv("/usr/bin/python3", args);
    perror("FlashClicker: no se puede ejecutar /usr/bin/python3");
    return 1;
}
