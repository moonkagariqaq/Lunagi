package main

import "esurfing/utils"

// Avoid transmitting the real computer name.
var HostName = utils.RandomString(10)
