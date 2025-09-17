subscription {
  target = "https://discord.com/api/webhooks/0000/gheucow5_1SD"

  feed {
    url = "${youtube_url}UCb9XDB0X13EEqUqCSsOhonQ"
  }

  feed {
    url = "${youtube_url}UCJc3p1FsUXycsocQSQ2-_mg"
  }

  feed {
    url = "${youtube_url}UCto7D1L-MiRoOziCXK9uT5Q"
  }

  feed {
    url = "${youtube_url}UCPSGAfyvoiJ81AxKjJWgK1w"
  }

  feed {
    url = "${youtube_url}UC1_7HIYWbuM4Oj2HYgdeOEQ"
  }

  feed {
    url = "${youtube_url}UCGKx5XhGuf09VERiw_QIemA"
  }
}

mysql {
  host = "localhost:3306"
  user = "root"
  password = "root"
  db_name = "rss"
}

logging {
  development = true
}
