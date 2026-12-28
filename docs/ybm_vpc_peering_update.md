## ybm vpc peering update

Update the application VPC CIDRs of a VPC peering

### Synopsis

Update the application VPC CIDRs of a VPC peering in YugabyteDB Aeon.

--app-vpc-cidr replaces the full list. To keep a CIDR, include it.
Applications in a removed CIDR lose access to your clusters at once, and their open connections close.
If an update fails, the peering goes to UPDATE_FAILED. Run the same command again to retry it, or delete the peering.

```
ybm vpc peering update [flags]
```

### Options

```
      --name string           [REQUIRED] Name of the VPC peering.
      --app-vpc-cidr string   [REQUIRED] Comma-separated list of all the application VPC CIDRs. It replaces the current list.
  -h, --help                  help for update
```

### Options inherited from parent commands

```
  -a, --apiKey string      YugabyteDB Aeon account API key
      --config string      config file (default is $HOME/.ybm-cli.yaml)
      --debug              Use debug mode, same as --logLevel debug
  -l, --logLevel string    Select the desired log level format(info). Default to info
      --no-color           Disable colors in output , default to false
  -o, --output string      Select the desired output format (table, json, pretty). Default to table
      --timeout duration   Wait command timeout, example: 5m, 1h. (default 168h0m0s)
      --wait               Wait until the task is completed, otherwise it will exit immediately, default to false
```

### SEE ALSO

* [ybm vpc peering](ybm_vpc_peering.md)	 - Manage VPC Peerings

