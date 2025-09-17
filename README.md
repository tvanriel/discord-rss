# Discord RSS

Put your favourite RSS feeds into your discord server.

# Running
Just put this into some cronjob, and it will scrape your feeds for you.
```shell
docker run docker.io/mitaka8/discord-rss -v $PWD/config.hcl /etc/discord-rss/config.hcl
```

# Configuration
```hcl
subscription {
  target = "https://discord.com/api/webhooks/0000/gheucow5_1SD"

  feed {
    url = "https://www.youtube.com/feeds/videos.xml?channel_id=UCGKx5XhGuf09VERiw_QIemA"
  }
}

mysql {
  host = "localhost:3306"
  user = "root"
  password = "root"
  db_name = "rss"
}

logging {
  development = false
}
```
