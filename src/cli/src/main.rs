//! 入口：qtcloud-feishu 命令行。

use std::process::ExitCode;

use clap::{CommandFactory, Parser, Subcommand};

use qtcloud_feishu_cli::import;
use qtcloud_feishu_cli::paths;
use qtcloud_feishu_cli::store::RawStore;

/// 量潮飞书云命令行工具
#[derive(Parser)]
#[command(name = "qtcloud-feishu", version, about = "量潮飞书云命令行工具")]
struct Cli {
    #[command(subcommand)]
    command: Option<Command>,
}

#[derive(Subcommand)]
enum Command {
    /// 把 lark-cli 的原始输出加工进本地 messages/ 缓存；设 QTCLOUD_PROVIDER_URL 时同批推给 provider
    /// （不调 lark-cli；推送失败报错，存下来以 provider 收到为准）
    Import {
        /// 来源：`-`＝标准输入（缺省）、JSON 文件、或装着若干 JSON 的目录
        #[arg(long, default_value = "-")]
        from: String,
    },
}

fn main() -> ExitCode {
    let cli = Cli::parse();
    let Some(Command::Import { from }) = cli.command else {
        // 其余子命令等形状定形再接：先校验参数并展示帮助
        let mut cmd = Cli::command();
        let _ = cmd.print_help();
        return ExitCode::SUCCESS;
    };

    let mirror = match paths::mirror_dir() {
        Ok(dir) => dir,
        Err(err) => {
            eprintln!("{err}");
            return ExitCode::FAILURE;
        }
    };
    let store = RawStore::new(mirror);
    match import::run(&from, &store) {
        Ok(report) if report.received == 0 => {
            println!("来源里没有消息：{from}");
            ExitCode::SUCCESS
        }
        Ok(report) => {
            println!(
                "加工完成：收到 {} 条，写入 messages/ {} 条，跳过 {} 条",
                report.received, report.written, report.skipped
            );
            if report.pushed > 0 {
                println!("推送 provider {} 条（QTCLOUD_PROVIDER_URL）", report.pushed);
            }
            if report.skipped > 0 {
                ExitCode::FAILURE
            } else {
                ExitCode::SUCCESS
            }
        }
        Err(err) => {
            eprintln!("{err}");
            ExitCode::FAILURE
        }
    }
}
