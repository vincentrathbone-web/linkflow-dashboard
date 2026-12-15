#=========================================================================#
# LinkFlow: passes linkflow.controll.co.za to the Go app on              #
# 127.0.0.1:8099. Custom Hestia proxy template; the copy in the repo is   #
# server/deploy/nginx/linkflow.tpl. Used only by linkflow.controll.co.za. #
#=========================================================================#

server {
	listen      %ip%:%proxy_port%;
	server_name %domain_idn% %alias_idn%;
	error_log   /var/log/%web_system%/domains/%domain%.error.log error;
	access_log  /var/log/%web_system%/domains/%domain%.log combined;
	access_log  /var/log/%web_system%/domains/%domain%.bytes bytes;

	include %home%/%user%/conf/web/%domain%/nginx.forcessl.conf*;

	client_max_body_size 20m;

	location / {
		proxy_pass         http://127.0.0.1:8099;
		proxy_set_header   Host $host;
		proxy_set_header   X-Real-IP $remote_addr;
		proxy_set_header   X-Forwarded-For $remote_addr;
		proxy_set_header   X-Forwarded-Proto $scheme;
		proxy_read_timeout 300s;
		proxy_send_timeout 300s;
	}

	include %home%/%user%/conf/web/%domain%/nginx.conf_*;
}
