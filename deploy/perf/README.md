# Storage benchmarks

Scripts behind the measurements in [docs/message-storage.md](../../docs/message-storage.md). They need Python 3 and `pymysql`, and a throwaway MySQL 8.4 database.

```sh
7link-im migrate                    # with IM_MYSQL_DSN pointing at the throwaway database
export IM_PERF_DSN=root@127.0.0.1:3306/im_perf
python seed.py                      # about 10 minutes; 6 million messages
python bench.py                     # best of three per query
python bench.py -x                  # with EXPLAIN ANALYZE
```

Give the server a buffer pool that holds the working set (`SET GLOBAL innodb_buffer_pool_size = 2147483648`) and run `bench.py` twice; the first run warms the cache.
