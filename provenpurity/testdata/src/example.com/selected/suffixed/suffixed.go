package suffixed

func CallsByOperatingSystem() string { return osName() } // want `CallsByOperatingSystem: ambient-read: build-selected-declaration-use of example\.com/selected/suffixed\.osName reads build-and-install-values`

func CallsByArchitecture() string { return archName() } // want `CallsByArchitecture: ambient-read: build-selected-declaration-use of example\.com/selected/suffixed\.archName reads build-and-install-values`

func CallsNeither() string { return plainName() } // want `CallsNeither: $`

func plainName() string { return "plain" } // want `plainName: $`
