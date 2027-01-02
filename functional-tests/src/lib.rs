#[cfg_attr(test, macro_use)]
extern crate lazy_static;
extern crate serde;
extern crate serde_json;
extern crate serde_yaml;
extern crate tempfile;

#[cfg(test)]
mod tests {
    extern crate serde;
    extern crate serde_json;
    extern crate serde_yaml;

    use serde_yaml::Value;
    use std::env;
    use std::fs::File;
    use std::io::{BufWriter, Read, Write};
    use std::os::unix::fs::PermissionsExt;
    use std::path::Path;
    use std::process::{Child, Command, Stdio};
    use tempfile::Builder;
    use tempfile::TempDir;
    const SOPS_BINARY_PATH: &'static str = "./sops";
    const KMS_KEY: &'static str = "FUNCTIONAL_TEST_KMS_ARN";

    macro_rules! assert_encrypted {
        ($object:expr, $key:expr) => {
            assert!($object.get(&$key).is_some());
            match *$object.get(&$key).unwrap() {
                Value::String(ref s) => {
                    assert!(s.starts_with("ENC["), "Value is not encrypted");
                }
                _ => panic!("Value under key was not a string"),
            }
        };
    }

    lazy_static! {
        static ref TMP_DIR: TempDir = Builder::new()
            .prefix("sops-functional-tests")
            .tempdir()
            .expect("Unable to create temporary directory");
    }

    fn prepare_temp_file(name: &str, contents: &[u8]) -> String {
        let file_path = TMP_DIR.path().join(name);
        let mut tmp_file =
            File::create(file_path.clone()).expect("Unable to create temporary file");
        tmp_file
            .write_all(&contents)
            .expect("Error writing to temporary file");
        file_path.to_string_lossy().into_owned()
    }

    #[test]
    fn encrypt_json_file() {
        let file_path = prepare_temp_file(
            "test_encrypt.json",
            b"{
    \"foo\": 2,
    \"bar\": \"baz\"
}",
        );
        let output = Command::new(SOPS_BINARY_PATH)
            .arg("encrypt")
            .arg(file_path.clone())
            .output()
            .expect("Error running sops");
        assert!(output.status.success(), "sops didn't exit successfully");
        let json = &String::from_utf8_lossy(&output.stdout);
        let data: Value = serde_json::from_str(json).expect("Error parsing sops's JSON output");
        match data.into() {
            Value::Mapping(m) => {
                assert!(
                    m.get(&Value::String("sops".to_owned())).is_some(),
                    "sops metadata branch not found"
                );
                assert_encrypted!(&m, Value::String("foo".to_owned()));
                assert_encrypted!(&m, Value::String("bar".to_owned()));
            }
            _ => panic!("sops's JSON output is not an object"),
        }
    }

    fn write_to_stdin(process: &Child, content: &[u8]) {
        let mut outstdin = process.stdin.as_ref().unwrap();
        let mut writer = BufWriter::new(&mut outstdin);
        writer.write_all(content).expect("Cannot write to stdin");
    }

    #[test]
    fn encrypt_from_stdin() {
        let process = Command::new(SOPS_BINARY_PATH)
            .arg("encrypt")
            .arg("--filename-override")
            .arg("test_encrypt.yaml")
            .arg("--output-type")
            .arg("json")
            .stdin(Stdio::piped())
            .stdout(Stdio::piped())
            .spawn()
            .expect("Error running sops");
        write_to_stdin(
            &process,
            b"foo: 2
bar: baz
",
        );
        let output = process.wait_with_output().expect("Failed to wait on sops");
        assert!(output.status.success(), "sops didn't exit successfully");
        let json = &String::from_utf8_lossy(&output.stdout);
        let data: Value = serde_json::from_str(json).expect("Error parsing sops's JSON output");
        match data.into() {
            Value::Mapping(m) => {
                assert!(
                    m.get(&Value::String("sops".to_owned())).is_some(),
                    "sops metadata branch not found"
                );
                assert_encrypted!(&m, Value::String("foo".to_owned()));
                assert_encrypted!(&m, Value::String("bar".to_owned()));
            }
            _ => panic!("sops's JSON output is not an object"),
        }
    }

    #[test]
    #[ignore]
    fn publish_json_file_s3() {
        let file_path = prepare_temp_file(
            "test_encrypt_publish_s3.json",
            b"{
    \"foo\": 2,
    \"bar\": \"baz\"
}",
        );
        assert!(
            Command::new(SOPS_BINARY_PATH)
                .arg("encrypt")
                .arg("-i")
                .arg(file_path.clone())
                .output()
                .expect("Error running sops")
                .status
                .success(),
            "SOPS failed to encrypt a file"
        );
        assert!(
            Command::new(SOPS_BINARY_PATH)
                .arg("publish")
                .arg("--yes")
                .arg(file_path.clone())
                .output()
                .expect("Error running sops")
                .status
                .success(),
            "sops failed to publish a file to S3"
        );

        //TODO: Check that file exists in S3 Bucket
    }

    #[test]
    fn publish_json_file_vault() {
        let file_path = prepare_temp_file(
            "test_encrypt_publish_vault.json",
            b"{
    \"foo\": 2,
    \"bar\": \"baz\"
}",
        );
        assert!(
            Command::new(SOPS_BINARY_PATH)
                .arg("encrypt")
                .arg("-i")
                .arg(file_path.clone())
                .output()
                .expect("Error running sops")
                .status
                .success(),
            "SOPS failed to encrypt a file"
        );
        assert!(
            Command::new(SOPS_BINARY_PATH)
                .arg("publish")
                .arg("--yes")
                .arg(file_path.clone())
                .output()
                .expect("Error running sops")
                .status
                .success(),
            "sops failed to publish a file to Vault"
        );

        //TODO: Check that file exists in Vault
    }

    #[test]
    fn publish_json_file_vault_version_1() {
        let file_path = prepare_temp_file(
            "test_encrypt_publish_vault_version_1.json",
            b"{
    \"foo\": 2,
    \"bar\": \"baz\"
}",
        );
        assert!(
            Command::new(SOPS_BINARY_PATH)
                .arg("encrypt")
                .arg("-i")
                .arg(file_path.clone())
                .output()
                .expect("Error running sops")
                .status
                .success(),
            "SOPS failed to encrypt a file"
        );
        assert!(
            Command::new(SOPS_BINARY_PATH)
                .arg("publish")
                .arg("--yes")
                .arg(file_path.clone())
                .output()
                .expect("Error running sops")
                .status
                .success(),
            "sops failed to publish a file to Vault"
        );

        //TODO: Check that file exists in Vault
    }

    #[test]
    fn publish_recursive_skips_unmatched_files() {
        let dir = TMP_DIR.path().join("publish_recursive");
        std::fs::create_dir_all(&dir).expect("Unable to create temporary directory");
        let matched_path = dir.join("test_encrypt_publish_vault.json");
        std::fs::write(&matched_path, b"{\"foo\": 2}").expect("Error writing to temporary file");
        // Walked before the matched file, so exit code 204 also shows the walk went on after it.
        std::fs::write(dir.join("skipped.json"), b"{\"foo\": 2}")
            .expect("Error writing to temporary file");
        assert!(
            Command::new(SOPS_BINARY_PATH)
                .arg("encrypt")
                .arg("-i")
                .arg(&matched_path)
                .output()
                .expect("Error running sops")
                .status
                .success(),
            "SOPS failed to encrypt a file"
        );
        let output = Command::new(SOPS_BINARY_PATH)
            .arg("publish")
            .arg("--yes")
            .arg("--recursive")
            .arg(&dir)
            .output()
            .expect("Error running sops");
        assert_eq!(
            output.status.code(),
            Some(204),
            "sops publish didn't report the skipped file"
        );
        let stderr = String::from_utf8_lossy(&output.stderr);
        assert!(
            stderr.contains("skipped.json: no matching destination rule"),
            "skipped file was not reported: {}",
            stderr
        );
        assert!(
            stderr.contains("skipped 1 of 2 files"),
            "number of skipped files was not reported: {}",
            stderr
        );
    }

    #[test]
    fn publish_recursive_reports_when_all_files_are_skipped() {
        let dir = TMP_DIR.path().join("publish_recursive_all_skipped");
        std::fs::create_dir_all(&dir).expect("Unable to create temporary directory");
        std::fs::write(dir.join("skipped.json"), b"{\"foo\": 2}")
            .expect("Error writing to temporary file");
        let output = Command::new(SOPS_BINARY_PATH)
            .arg("publish")
            .arg("--yes")
            .arg("--recursive")
            .arg(&dir)
            .output()
            .expect("Error running sops");
        assert_eq!(
            output.status.code(),
            Some(204),
            "sops publish didn't report the skipped file"
        );
        let stderr = String::from_utf8_lossy(&output.stderr);
        assert!(
            stderr.contains("skipped all files"),
            "sops publish didn't report that nothing was published: {}",
            stderr
        );
    }

    #[test]
    #[ignore]
    fn encrypt_json_file_kms() {
        let kms_arn =
            env::var(KMS_KEY).expect("Expected $FUNCTIONAL_TEST_KMS_ARN env var to be set");

        let file_path = prepare_temp_file(
            "test_encrypt_kms.json",
            b"{
    \"foo\": 2,
    \"bar\": \"baz\"
}",
        );

        let output = Command::new(SOPS_BINARY_PATH)
            .arg("encrypt")
            .arg("--kms")
            .arg(kms_arn)
            .arg(file_path.clone())
            .output()
            .expect("Error running sops");
        assert!(output.status.success(), "sops didn't exit successfully");
        let json = &String::from_utf8_lossy(&output.stdout);
        let data: Value = serde_json::from_str(json).expect("Error parsing sops's JSON output");
        match data.into() {
            Value::Mapping(m) => {
                assert!(
                    m.get(&Value::String("sops".to_owned())).is_some(),
                    "sops metadata branch not found"
                );
                assert_encrypted!(&m, Value::String("foo".to_owned()));
                assert_encrypted!(&m, Value::String("bar".to_owned()));
            }
            _ => panic!("sops's JSON output is not an object"),
        }
    }

    #[test]
    fn test_ini_values_as_strings() {
        let file_path = prepare_temp_file(
            "test_ini_values_as_strings.yaml",
            b"the_section:
  int: 123
  float: 1.23
  bool: true
  date: 2025-01-02
  timestamp: 2025-01-02 03:04:05
  utc_timestamp: 2025-01-02T03:04:05Z
  string: this is a string",
        );
        assert!(
            Command::new(SOPS_BINARY_PATH)
                .arg("encrypt")
                .arg("-i")
                .arg(file_path.clone())
                .output()
                .expect("Error running sops")
                .status
                .success(),
            "sops didn't exit successfully"
        );
        let output = Command::new(SOPS_BINARY_PATH)
            .arg("decrypt")
            .arg("--output-type")
            .arg("ini")
            .arg(file_path.clone())
            .output()
            .expect("Error running sops");
        println!(
            "stdout: {}, stderr: {}",
            String::from_utf8_lossy(&output.stdout),
            String::from_utf8_lossy(&output.stderr)
        );
        assert!(output.status.success(), "sops didn't exit successfully");
        let data = &String::from_utf8_lossy(&output.stdout);
        assert!(
            data == "[the_section]
int           = 123
float         = 1.23
bool          = true
date          = 2025-01-02T00:00:00Z
timestamp     = 2025-01-02T03:04:05Z
utc_timestamp = 2025-01-02T03:04:05Z
string        = this is a string
"
        );
    }

    #[test]
    fn encrypt_yaml_file() {
        let file_path = prepare_temp_file(
            "test_encrypt.yaml",
            b"foo: 2
bar: baz",
        );
        let output = Command::new(SOPS_BINARY_PATH)
            .arg("encrypt")
            .arg(file_path.clone())
            .output()
            .expect("Error running sops");
        assert!(output.status.success(), "sops didn't exit successfully");
        let json = &String::from_utf8_lossy(&output.stdout);
        let data: Value = serde_yaml::from_str(&json).expect("Error parsing sops's JSON output");
        match data.into() {
            Value::Mapping(m) => {
                assert!(
                    m.get(&Value::String("sops".to_owned())).is_some(),
                    "sops metadata branch not found"
                );
                assert_encrypted!(&m, Value::String("foo".to_owned()));
                assert_encrypted!(&m, Value::String("bar".to_owned()));
            }
            _ => panic!("sops's YAML output is not a mapping"),
        }
    }

    #[test]
    fn set_json_file_update() {
        let file_path =
            prepare_temp_file("test_set_update.json", r#"{"a": 2, "b": "ba"}"#.as_bytes());
        assert!(
            Command::new(SOPS_BINARY_PATH)
                .arg("encrypt")
                .arg("-i")
                .arg(file_path.clone())
                .output()
                .expect("Error running sops")
                .status
                .success(),
            "sops didn't exit successfully"
        );
        let output = Command::new(SOPS_BINARY_PATH)
            .arg("set")
            .arg(file_path.clone())
            .arg(r#"["a"]"#)
            .arg(r#"{"aa": "aaa"}"#)
            .output()
            .expect("Error running sops");
        println!(
            "stdout: {}, stderr: {}",
            String::from_utf8_lossy(&output.stdout),
            String::from_utf8_lossy(&output.stderr)
        );
        assert!(output.status.success(), "sops didn't exit successfully");
        let mut s = String::new();
        File::open(file_path)
            .unwrap()
            .read_to_string(&mut s)
            .unwrap();
        let data: Value = serde_json::from_str(&s).expect("Error parsing sops's JSON output");
        if let Value::Mapping(data) = data {
            let a = data.get(&Value::String("a".to_owned())).unwrap();
            if let &Value::Mapping(ref a) = a {
                assert_encrypted!(&a, Value::String("aa".to_owned()));
                return;
            }
        }
        panic!("Output JSON does not have the expected structure");
    }

    #[test]
    fn set_json_file_update_idempotent_write() {
        let file_path = prepare_temp_file(
            "test_set_update_idempotent_write.json",
            r#"{"a": 2, "b": "ba"}"#.as_bytes(),
        );
        assert!(
            Command::new(SOPS_BINARY_PATH)
                .arg("encrypt")
                .arg("-i")
                .arg(file_path.clone())
                .output()
                .expect("Error running sops")
                .status
                .success(),
            "sops didn't exit successfully"
        );
        let mut before = String::new();
        File::open(file_path.clone())
            .unwrap()
            .read_to_string(&mut before)
            .unwrap();
        let output = Command::new(SOPS_BINARY_PATH)
            .arg("set")
            .arg("--output-type")
            .arg("yaml")
            .arg(file_path.clone())
            .arg(r#"["b"]"#)
            .arg(r#""ba""#)
            .output()
            .expect("Error running sops");
        println!(
            "stdout: {}, stderr: {}",
            String::from_utf8_lossy(&output.stdout),
            String::from_utf8_lossy(&output.stderr)
        );
        assert!(output.status.success(), "sops didn't exit successfully");
        let mut after = String::new();
        File::open(file_path.clone())
            .unwrap()
            .read_to_string(&mut after)
            .unwrap();
        assert!(before != after);
        assert!(after.starts_with("a: "));
        let output = Command::new(SOPS_BINARY_PATH)
            .arg("decrypt")
            .arg("--input-type")
            .arg("yaml")
            .arg("--output-type")
            .arg("yaml")
            .arg(file_path.clone())
            .output()
            .expect("Error running sops");
        println!(
            "stdout: {}, stderr: {}",
            String::from_utf8_lossy(&output.stdout),
            String::from_utf8_lossy(&output.stderr)
        );
        let data = &String::from_utf8_lossy(&output.stdout);
        assert!(data == "a: 2\nb: ba\n");
    }

    #[test]
    fn set_json_file_update_idempotent_nowrite() {
        let file_path = prepare_temp_file(
            "test_set_update_idempotent_nowrite.json",
            r#"{"a": 2, "b": "ba"}"#.as_bytes(),
        );
        assert!(
            Command::new(SOPS_BINARY_PATH)
                .arg("encrypt")
                .arg("-i")
                .arg(file_path.clone())
                .output()
                .expect("Error running sops")
                .status
                .success(),
            "sops didn't exit successfully"
        );
        let mut before = String::new();
        File::open(file_path.clone())
            .unwrap()
            .read_to_string(&mut before)
            .unwrap();
        let output = Command::new(SOPS_BINARY_PATH)
            .arg("set")
            .arg("--output-type")
            .arg("yaml")
            .arg("--idempotent")
            .arg(file_path.clone())
            .arg(r#"["b"]"#)
            .arg(r#""ba""#)
            .output()
            .expect("Error running sops");
        println!(
            "stdout: {}, stderr: {}",
            String::from_utf8_lossy(&output.stdout),
            String::from_utf8_lossy(&output.stderr)
        );
        assert!(output.status.success(), "sops didn't exit successfully");
        let mut after = String::new();
        File::open(file_path.clone())
            .unwrap()
            .read_to_string(&mut after)
            .unwrap();
        println!("before: {}\nafter: {}", &before, &after,);
        assert!(before == after);
    }

    #[test]
    fn set_json_file_insert() {
        let file_path =
            prepare_temp_file("test_set_insert.json", r#"{"a": 2, "b": "ba"}"#.as_bytes());
        assert!(
            Command::new(SOPS_BINARY_PATH)
                .arg("encrypt")
                .arg("-i")
                .arg(file_path.clone())
                .output()
                .expect("Error running sops")
                .status
                .success(),
            "sops didn't exit successfully"
        );
        let output = Command::new(SOPS_BINARY_PATH)
            .arg("set")
            .arg(file_path.clone())
            .arg(r#"["c"]"#)
            .arg(r#"{"cc": "ccc"}"#)
            .output()
            .expect("Error running sops");
        println!(
            "stdout: {}, stderr: {}",
            String::from_utf8_lossy(&output.stdout),
            String::from_utf8_lossy(&output.stderr)
        );
        assert!(output.status.success(), "sops didn't exit successfully");
        let mut s = String::new();
        File::open(file_path)
            .unwrap()
            .read_to_string(&mut s)
            .unwrap();
        let data: Value = serde_json::from_str(&s).expect("Error parsing sops's JSON output");
        if let Value::Mapping(data) = data {
            let a = data.get(&Value::String("c".to_owned())).unwrap();
            if let &Value::Mapping(ref a) = a {
                assert_encrypted!(&a, Value::String("cc".to_owned()));
                return;
            }
        }
        panic!("Output JSON does not have the expected structure");
    }

    #[test]
    fn set_json_file_insert_with_value_file() {
        let file_path = prepare_temp_file(
            "test_set_json_file_insert_with_value_file.json",
            r#"{"a": 2, "b": "ba"}"#.as_bytes(),
        );
        let value_file = prepare_temp_file("insert_value_file.json", r#"{"cc": "ccc"}"#.as_bytes());
        assert!(
            Command::new(SOPS_BINARY_PATH)
                .arg("encrypt")
                .arg("-i")
                .arg(file_path.clone())
                .output()
                .expect("Error running sops")
                .status
                .success(),
            "sops didn't exit successfully"
        );
        let output = Command::new(SOPS_BINARY_PATH)
            .arg("set")
            .arg("--value-file")
            .arg(file_path.clone())
            .arg(r#"["c"]"#)
            .arg(value_file.clone())
            .output()
            .expect("Error running sops");
        println!(
            "stdout: {}, stderr: {}",
            String::from_utf8_lossy(&output.stdout),
            String::from_utf8_lossy(&output.stderr)
        );
        assert!(output.status.success(), "sops didn't exit successfully");
        let mut s = String::new();
        File::open(file_path)
            .unwrap()
            .read_to_string(&mut s)
            .unwrap();
        let data: Value = serde_json::from_str(&s).expect("Error parsing sops's JSON output");
        if let Value::Mapping(data) = data {
            let a = data.get(&Value::String("c".to_owned())).unwrap();
            if let &Value::Mapping(ref a) = a {
                assert_encrypted!(&a, Value::String("cc".to_owned()));
                return;
            }
        }
        panic!("Output JSON does not have the expected structure");
    }

    #[test]
    fn set_json_file_insert_with_value_stdin() {
        let file_path = prepare_temp_file(
            "test_set_json_file_insert_with_value_stdin.json",
            r#"{"a": 2, "b": "ba"}"#.as_bytes(),
        );
        assert!(
            Command::new(SOPS_BINARY_PATH)
                .arg("encrypt")
                .arg("-i")
                .arg(file_path.clone())
                .output()
                .expect("Error running sops")
                .status
                .success(),
            "sops didn't exit successfully"
        );
        // let value_file = prepare_temp_file("insert_value_file.json", r#"{"cc": "ccc"}"#.as_bytes());
        let process = Command::new(SOPS_BINARY_PATH)
            .arg("set")
            .arg("--value-stdin")
            .arg(file_path.clone())
            .arg(r#"["c"]"#)
            .stdin(Stdio::piped())
            .stdout(Stdio::piped())
            .spawn()
            .expect("Error running sops");
        write_to_stdin(&process, b"{\"cc\": \"ccc\"}");
        let output = process.wait_with_output().expect("Failed to wait on sops");
        println!(
            "stdout: {}, stderr: {}",
            String::from_utf8_lossy(&output.stdout),
            String::from_utf8_lossy(&output.stderr)
        );
        assert!(output.status.success(), "sops didn't exit successfully");
        let mut s = String::new();
        File::open(file_path)
            .unwrap()
            .read_to_string(&mut s)
            .unwrap();
        let data: Value = serde_json::from_str(&s).expect("Error parsing sops's JSON output");
        if let Value::Mapping(data) = data {
            let a = data.get(&Value::String("c".to_owned())).unwrap();
            if let &Value::Mapping(ref a) = a {
                assert_encrypted!(&a, Value::String("cc".to_owned()));
                return;
            }
        }
        panic!("Output JSON does not have the expected structure");
    }

    #[test]
    fn set_yaml_file_update() {
        let file_path = prepare_temp_file(
            "test_set_update.yaml",
            r#"a: 2
b: ba"#
                .as_bytes(),
        );
        assert!(
            Command::new(SOPS_BINARY_PATH)
                .arg("encrypt")
                .arg("-i")
                .arg(file_path.clone())
                .output()
                .expect("Error running sops")
                .status
                .success(),
            "sops didn't exit successfully"
        );
        let output = Command::new(SOPS_BINARY_PATH)
            .arg("set")
            .arg(file_path.clone())
            .arg(r#"["a"]"#)
            .arg(r#"{"aa": "aaa"}"#)
            .output()
            .expect("Error running sops");
        println!(
            "stdout: {}, stderr: {}",
            String::from_utf8_lossy(&output.stdout),
            String::from_utf8_lossy(&output.stderr)
        );
        assert!(output.status.success(), "sops didn't exit successfully");
        let mut s = String::new();
        File::open(file_path)
            .unwrap()
            .read_to_string(&mut s)
            .unwrap();
        let data: Value = serde_yaml::from_str(&s).expect("Error parsing sops's JSON output");
        if let Value::Mapping(data) = data {
            let a = data.get(&Value::String("a".to_owned())).unwrap();
            if let &Value::Mapping(ref a) = a {
                assert_encrypted!(&a, Value::String("aa".to_owned()));
                return;
            }
        }
        panic!("Output JSON does not have the expected structure");
    }

    #[test]
    fn set_yaml_file_insert() {
        let file_path = prepare_temp_file(
            "test_set_insert.yaml",
            r#"a: 2
b: ba"#
                .as_bytes(),
        );
        assert!(
            Command::new(SOPS_BINARY_PATH)
                .arg("encrypt")
                .arg("-i")
                .arg(file_path.clone())
                .output()
                .expect("Error running sops")
                .status
                .success(),
            "sops didn't exit successfully"
        );
        let output = Command::new(SOPS_BINARY_PATH)
            .arg("set")
            .arg(file_path.clone())
            .arg(r#"["c"]"#)
            .arg(r#"{"cc": "ccc"}"#)
            .output()
            .expect("Error running sops");
        println!(
            "stdout: {}, stderr: {}",
            String::from_utf8_lossy(&output.stdout),
            String::from_utf8_lossy(&output.stderr)
        );
        assert!(output.status.success(), "sops didn't exit successfully");
        let mut s = String::new();
        File::open(file_path)
            .unwrap()
            .read_to_string(&mut s)
            .unwrap();
        let data: Value = serde_yaml::from_str(&s).expect("Error parsing sops's JSON output");
        if let Value::Mapping(data) = data {
            let a = data.get(&Value::String("c".to_owned())).unwrap();
            if let &Value::Mapping(ref a) = a {
                assert_encrypted!(&a, Value::String("cc".to_owned()));
                return;
            }
        }
        panic!("Output YAML does not have the expected structure");
    }

    #[test]
    fn set_yaml_file_string() {
        let file_path = prepare_temp_file(
            "test_set_string.yaml",
            r#"a: 2
b: ba"#
                .as_bytes(),
        );
        assert!(
            Command::new(SOPS_BINARY_PATH)
                .arg("encrypt")
                .arg("-i")
                .arg(file_path.clone())
                .output()
                .expect("Error running sops")
                .status
                .success(),
            "sops didn't exit successfully"
        );
        assert!(
            Command::new(SOPS_BINARY_PATH)
                .arg("set")
                .arg(file_path.clone())
                .arg(r#"["a"]"#)
                .arg(r#""aaa""#)
                .output()
                .expect("Error running sops")
                .status
                .success(),
            "sops didn't exit successfully"
        );
        let output = Command::new(SOPS_BINARY_PATH)
            .arg("decrypt")
            .arg("-i")
            .arg(file_path.clone())
            .output()
            .expect("Error running sops");
        println!(
            "stdout: {}, stderr: {}",
            String::from_utf8_lossy(&output.stdout),
            String::from_utf8_lossy(&output.stderr)
        );
        assert!(output.status.success(), "sops didn't exit successfully");
        let mut s = String::new();
        File::open(file_path)
            .unwrap()
            .read_to_string(&mut s)
            .unwrap();
        let data: Value = serde_yaml::from_str(&s).expect("Error parsing sops's YAML output");
        if let Value::Mapping(data) = data {
            let a = data.get(&Value::String("a".to_owned())).unwrap();
            assert_eq!(a, &Value::String("aaa".to_owned()));
        } else {
            panic!("Output JSON does not have the expected structure");
        }
    }

    #[test]
    fn set_yaml_file_string_compat() {
        let file_path = prepare_temp_file(
            "test_set_string_compat.yaml",
            r#"a: 2
b: ba"#
                .as_bytes(),
        );
        assert!(
            Command::new(SOPS_BINARY_PATH)
                .arg("-e")
                .arg("-i")
                .arg(file_path.clone())
                .output()
                .expect("Error running sops")
                .status
                .success(),
            "sops didn't exit successfully"
        );
        assert!(
            Command::new(SOPS_BINARY_PATH)
                .arg("--set")
                .arg(r#"["a"] "aaa""#)
                .arg("-i")
                .arg(file_path.clone())
                .output()
                .expect("Error running sops")
                .status
                .success(),
            "sops didn't exit successfully"
        );
        let output = Command::new(SOPS_BINARY_PATH)
            .arg("-d")
            .arg("-i")
            .arg(file_path.clone())
            .output()
            .expect("Error running sops");
        println!(
            "stdout: {}, stderr: {}",
            String::from_utf8_lossy(&output.stdout),
            String::from_utf8_lossy(&output.stderr)
        );
        assert!(output.status.success(), "sops didn't exit successfully");
        let mut s = String::new();
        File::open(file_path)
            .unwrap()
            .read_to_string(&mut s)
            .unwrap();
        let data: Value = serde_yaml::from_str(&s).expect("Error parsing sops's YAML output");
        if let Value::Mapping(data) = data {
            let a = data.get(&Value::String("a".to_owned())).unwrap();
            assert_eq!(a, &Value::String("aaa".to_owned()));
        } else {
            panic!("Output JSON does not have the expected structure");
        }
    }

    #[test]
    fn test_yaml_time() {
        let file_path = prepare_temp_file(
            "test_time.yaml",
            r#"a: 2024-01-01
b: 2006-01-02T15:04:05+07:06"#
                .as_bytes(),
        );
        assert!(
            Command::new(SOPS_BINARY_PATH)
                .arg("encrypt")
                .arg("-i")
                .arg(file_path.clone())
                .output()
                .expect("Error running sops")
                .status
                .success(),
            "sops didn't exit successfully"
        );
        let output = Command::new(SOPS_BINARY_PATH)
            .arg("decrypt")
            .arg("-i")
            .arg(file_path.clone())
            .output()
            .expect("Error running sops");
        println!(
            "stdout: {}, stderr: {}",
            String::from_utf8_lossy(&output.stdout),
            String::from_utf8_lossy(&output.stderr)
        );
        assert!(output.status.success(), "sops didn't exit successfully");
        let mut s = String::new();
        File::open(file_path)
            .unwrap()
            .read_to_string(&mut s)
            .unwrap();
        assert_eq!(
            s,
            r#"a: 2024-01-01T00:00:00Z
b: 2006-01-02T15:04:05+07:06
"#
        );
    }

    #[test]
    fn unset_json_file() {
        // Test removal of tree branch
        let file_path = prepare_temp_file(
            "test_unset.json",
            r#"{"a": 2, "b": "ba", "c": [1,2]}"#.as_bytes(),
        );
        assert!(
            Command::new(SOPS_BINARY_PATH)
                .arg("encrypt")
                .arg("-i")
                .arg(file_path.clone())
                .output()
                .expect("Error running sops")
                .status
                .success(),
            "sops didn't exit successfully"
        );
        let output = Command::new(SOPS_BINARY_PATH)
            .arg("unset")
            .arg(file_path.clone())
            .arg(r#"["a"]"#)
            .output()
            .expect("Error running sops");
        println!(
            "stdout: {}, stderr: {}",
            String::from_utf8_lossy(&output.stdout),
            String::from_utf8_lossy(&output.stderr)
        );
        assert!(output.status.success(), "sops didn't exit successfully");
        let mut content = String::new();
        File::open(file_path.clone())
            .unwrap()
            .read_to_string(&mut content)
            .unwrap();
        let data: Value = serde_json::from_str(&content).expect("Error parsing sops's JSON output");
        if let Value::Mapping(data) = data {
            assert!(!data.contains_key(&Value::String("a".to_owned())));
            assert!(data.contains_key(&Value::String("b".to_owned())));
        } else {
            panic!("Output JSON does not have the expected structure");
        }

        // Test idempotent unset
        let output = Command::new(SOPS_BINARY_PATH)
            .arg("unset")
            .arg("--idempotent")
            .arg(file_path.clone())
            .arg(r#"["a"]"#)
            .output()
            .expect("Error running sops");
        println!(
            "stdout: {}, stderr: {}",
            String::from_utf8_lossy(&output.stdout),
            String::from_utf8_lossy(&output.stderr)
        );
        assert!(output.status.success(), "sops didn't exit successfully");
        let mut idempotent_content = String::new();
        File::open(file_path.clone())
            .unwrap()
            .read_to_string(&mut idempotent_content)
            .unwrap();
        assert!(idempotent_content == content);

        // Test removal of list item
        let output = Command::new(SOPS_BINARY_PATH)
            .arg("unset")
            .arg(file_path.clone())
            .arg(r#"["c"][1]"#)
            .output()
            .expect("Error running sops");
        println!(
            "stdout: {}, stderr: {}",
            String::from_utf8_lossy(&output.stdout),
            String::from_utf8_lossy(&output.stderr)
        );
        assert!(output.status.success(), "sops didn't exit successfully");
        let mut content = String::new();
        File::open(file_path.clone())
            .unwrap()
            .read_to_string(&mut content)
            .unwrap();
        let data: Value = serde_json::from_str(&content).expect("Error parsing sops's JSON output");
        if let Value::Mapping(data) = data {
            assert_eq!(data["c"].as_sequence().unwrap().len(), 1);
        } else {
            panic!("Output JSON does not have the expected structure");
        }

        // Test idempotent unset list item
        let output = Command::new(SOPS_BINARY_PATH)
            .arg("unset")
            .arg("--idempotent")
            .arg(file_path.clone())
            .arg(r#"["c"][1]"#)
            .output()
            .expect("Error running sops");
        println!(
            "stdout: {}, stderr: {}",
            String::from_utf8_lossy(&output.stdout),
            String::from_utf8_lossy(&output.stderr)
        );
        assert!(output.status.success(), "sops didn't exit successfully");
        let mut idempotent_content = String::new();
        File::open(file_path.clone())
            .unwrap()
            .read_to_string(&mut idempotent_content)
            .unwrap();
        assert!(idempotent_content == content);
    }

    #[test]
    fn unset_yaml_file() {
        // Test removal of tree branch
        let file_path = prepare_temp_file(
            "test_unset.yaml",
            r#"{"a": 2, "b": "ba", "c": [1,2]}"#.as_bytes(),
        );
        assert!(
            Command::new(SOPS_BINARY_PATH)
                .arg("encrypt")
                .arg("-i")
                .arg(file_path.clone())
                .output()
                .expect("Error running sops")
                .status
                .success(),
            "sops didn't exit successfully"
        );
        let output = Command::new(SOPS_BINARY_PATH)
            .arg("unset")
            .arg(file_path.clone())
            .arg(r#"["a"]"#)
            .output()
            .expect("Error running sops");
        println!(
            "stdout: {}, stderr: {}",
            String::from_utf8_lossy(&output.stdout),
            String::from_utf8_lossy(&output.stderr)
        );
        assert!(output.status.success(), "sops didn't exit successfully");
        let mut content = String::new();
        File::open(file_path.clone())
            .unwrap()
            .read_to_string(&mut content)
            .unwrap();
        let data: Value = serde_yaml::from_str(&content).expect("Error parsing sops's YAML output");
        if let Value::Mapping(data) = data {
            assert!(!data.contains_key(&Value::String("a".to_owned())));
            assert!(data.contains_key(&Value::String("b".to_owned())));
        } else {
            panic!("Output YAML does not have the expected structure");
        }

        // Test idempotent unset
        let output = Command::new(SOPS_BINARY_PATH)
            .arg("unset")
            .arg("--idempotent")
            .arg(file_path.clone())
            .arg(r#"["a"]"#)
            .output()
            .expect("Error running sops");
        println!(
            "stdout: {}, stderr: {}",
            String::from_utf8_lossy(&output.stdout),
            String::from_utf8_lossy(&output.stderr)
        );
        assert!(output.status.success(), "sops didn't exit successfully");
        let mut idempotent_content = String::new();
        File::open(file_path.clone())
            .unwrap()
            .read_to_string(&mut idempotent_content)
            .unwrap();
        assert!(idempotent_content == content);

        // Test removal of list item
        let output = Command::new(SOPS_BINARY_PATH)
            .arg("unset")
            .arg(file_path.clone())
            .arg(r#"["c"][0]"#)
            .output()
            .expect("Error running sops");
        println!(
            "stdout: {}, stderr: {}",
            String::from_utf8_lossy(&output.stdout),
            String::from_utf8_lossy(&output.stderr)
        );
        assert!(output.status.success(), "sops didn't exit successfully");
        let mut content = String::new();
        File::open(file_path.clone())
            .unwrap()
            .read_to_string(&mut content)
            .unwrap();
        let data: Value = serde_yaml::from_str(&content).expect("Error parsing sops's YAML output");
        if let Value::Mapping(data) = data {
            assert_eq!(data["c"].as_sequence().unwrap().len(), 1);
        } else {
            panic!("Output YAML does not have the expected structure");
        }

        // Test idempotent unset list item
        let output = Command::new(SOPS_BINARY_PATH)
            .arg("unset")
            .arg("--idempotent")
            .arg(file_path.clone())
            .arg(r#"["c"][1]"#)
            .output()
            .expect("Error running sops");
        println!(
            "stdout: {}, stderr: {}",
            String::from_utf8_lossy(&output.stdout),
            String::from_utf8_lossy(&output.stderr)
        );
        assert!(output.status.success(), "sops didn't exit successfully");
        let mut idempotent_content = String::new();
        File::open(file_path.clone())
            .unwrap()
            .read_to_string(&mut idempotent_content)
            .unwrap();
        assert!(idempotent_content == content);
    }

    #[test]
    fn replace_yaml_file_with_stdin() {
        let file_path =
            prepare_temp_file("test_replace_with_stdin.yaml", b"a: 1\nb: old\nc:\n- d\n");
        assert!(
            Command::new(SOPS_BINARY_PATH)
                .arg("encrypt")
                .arg("-i")
                .arg(file_path.clone())
                .output()
                .expect("Error running sops")
                .status
                .success(),
            "sops didn't exit successfully"
        );
        let before = std::fs::read_to_string(file_path.clone()).unwrap();

        let replace = |plaintext: &[u8]| {
            let process = Command::new(SOPS_BINARY_PATH)
                .arg("replace")
                .arg("--idempotent")
                .arg("--stdin")
                .arg(file_path.clone())
                .stdin(Stdio::piped())
                .stdout(Stdio::piped())
                .stderr(Stdio::piped())
                .spawn()
                .expect("Error running sops");
            write_to_stdin(&process, plaintext);
            let output = process.wait_with_output().expect("Failed to wait on sops");
            println!(
                "stdout: {}, stderr: {}",
                String::from_utf8_lossy(&output.stdout),
                String::from_utf8_lossy(&output.stderr)
            );
            output.status.success()
        };

        // Contents that are empty, invalid, or the same do not change the file
        assert!(!replace(b""), "sops accepted empty contents");
        assert!(!replace(b"a: ["), "sops accepted invalid contents");
        assert!(replace(b"a: 1\nb: old\nc:\n- d\n"));
        assert_eq!(before, std::fs::read_to_string(file_path.clone()).unwrap());

        assert!(replace(b"a: 1\nb: new\nc:\n- d\n"));
        let after = std::fs::read_to_string(file_path.clone()).unwrap();
        let before: Value = serde_yaml::from_str(&before).unwrap();
        let after: Value = serde_yaml::from_str(&after).unwrap();
        assert_eq!(before["a"], after["a"]);
        assert_ne!(before["b"], after["b"]);
        assert_eq!(before["c"], after["c"]);

        let output = Command::new(SOPS_BINARY_PATH)
            .arg("decrypt")
            .arg("--extract")
            .arg("[\"b\"]")
            .arg(file_path.clone())
            .output()
            .expect("Error running sops");
        assert!(output.status.success(), "sops didn't exit successfully");
        assert_eq!(output.stdout, b"new");
    }

    #[test]
    fn replace_binary_file_with_file() {
        let file_path = prepare_temp_file("test_replace_with_file.bin", b"old");
        // The extension of the unencrypted file does not matter
        let plaintext_path = prepare_temp_file("test_replace_with_file.json", b"new\x00\n");
        assert!(
            Command::new(SOPS_BINARY_PATH)
                .arg("encrypt")
                .arg("-i")
                .arg(file_path.clone())
                .output()
                .expect("Error running sops")
                .status
                .success(),
            "sops didn't exit successfully"
        );

        let replace = |arguments: &[&String]| {
            let output = Command::new(SOPS_BINARY_PATH)
                .arg("replace")
                .args(arguments)
                .output()
                .expect("Error running sops");
            println!(
                "stdout: {}, stderr: {}",
                String::from_utf8_lossy(&output.stdout),
                String::from_utf8_lossy(&output.stderr)
            );
            output.status.success()
        };
        assert!(!replace(&[&file_path]), "sops accepted a missing argument");
        assert!(
            !replace(&[&file_path, &file_path]),
            "sops accepted the encrypted file as the unencrypted file"
        );
        assert!(replace(&[&file_path, &plaintext_path]));

        let output = Command::new(SOPS_BINARY_PATH)
            .arg("decrypt")
            .arg(file_path.clone())
            .output()
            .expect("Error running sops");
        assert!(output.status.success(), "sops didn't exit successfully");
        assert_eq!(output.stdout, b"new\x00\n");
    }

    #[test]
    fn decrypt_file_no_mac() {
        let file_path = prepare_temp_file(
            "test_decrypt_no_mac.yaml",
            include_bytes!("../res/no_mac.yaml"),
        );
        assert!(
            !Command::new(SOPS_BINARY_PATH)
                .arg("decrypt")
                .arg(file_path.clone())
                .output()
                .expect("Error running sops")
                .status
                .success(),
            "SOPS allowed decrypting a file with no MAC without --ignore-mac"
        );

        assert!(
            Command::new(SOPS_BINARY_PATH)
                .arg("decrypt")
                .arg("--ignore-mac")
                .arg(file_path.clone())
                .output()
                .expect("Error running sops")
                .status
                .success(),
            "SOPS failed to decrypt a file with no MAC with --ignore-mac passed in"
        );
    }

    #[test]
    fn decrypt_from_stdin() {
        let process = Command::new(SOPS_BINARY_PATH)
            .arg("decrypt")
            .arg("--input-type")
            .arg("yaml")
            .arg("--output-type")
            .arg("yaml")
            .stdin(Stdio::piped())
            .stdout(Stdio::piped())
            .spawn()
            .expect("Error running sops");
        write_to_stdin(&process, include_bytes!("../res/comments.enc.yaml"));
        let output = process.wait_with_output().expect("Failed to wait on sops");
        assert!(output.status.success(), "sops didn't exit successfully");
        let yaml = &String::from_utf8_lossy(&output.stdout);
        let data: Value = serde_yaml::from_str(&yaml).expect("Error parsing sops's YAML output");
        match data.into() {
            Value::Mapping(m) => {
                assert!(
                    m.get(&Value::String("sops".to_owned())).is_none(),
                    "sops metadata branch found"
                );
                assert_eq!(m["lorem"], Value::String("ipsum".to_owned()));
                assert_eq!(m["dolor"], Value::String("sit".to_owned()));
            }
            _ => panic!("sops's JSON output is not an object"),
        }
    }

    #[test]
    fn encrypt_comments() {
        let file_path = "res/comments.yaml";
        let output = Command::new(SOPS_BINARY_PATH)
            .arg("encrypt")
            .arg(file_path)
            .output()
            .expect("Error running sops");
        assert!(output.status.success(), "SOPS didn't return successfully");
        assert!(
            !String::from_utf8_lossy(&output.stdout).contains("first comment in file"),
            "Comment was not encrypted"
        );
        assert!(
            !String::from_utf8_lossy(&output.stdout).contains("this-is-a-comment"),
            "Comment was not encrypted"
        );
    }

    #[test]
    fn encrypt_comments_list() {
        let file_path = "res/comments_list.yaml";
        let output = Command::new(SOPS_BINARY_PATH)
            .arg("encrypt")
            .arg(file_path)
            .output()
            .expect("Error running sops");
        assert!(output.status.success(), "SOPS didn't return successfully");
        assert!(
            !String::from_utf8_lossy(&output.stdout).contains("this-is-a-comment"),
            "Comment was not encrypted"
        );
        assert!(
            !String::from_utf8_lossy(&output.stdout).contains("this-is-a-comment"),
            "Comment was not encrypted"
        );
    }

    #[test]
    fn decrypt_comments() {
        let file_path = "res/comments.enc.yaml";
        let output = Command::new(SOPS_BINARY_PATH)
            .arg("decrypt")
            .arg(file_path)
            .output()
            .expect("Error running sops");
        assert!(output.status.success(), "SOPS didn't return successfully");
        assert!(
            String::from_utf8_lossy(&output.stdout).contains("first comment in file"),
            "Comment was not decrypted"
        );
        assert!(
            String::from_utf8_lossy(&output.stdout).contains("this-is-a-comment"),
            "Comment was not decrypted"
        );
    }

    #[test]
    fn decrypt_comments_unencrypted_comments() {
        let file_path = "res/comments_unencrypted_comments.yaml";
        let output = Command::new(SOPS_BINARY_PATH)
            .arg("decrypt")
            .arg(file_path)
            .output()
            .expect("Error running sops");
        assert!(output.status.success(), "SOPS didn't return successfully");
        assert!(
            String::from_utf8_lossy(&output.stdout).contains("first comment in file"),
            "Comment was not decrypted"
        );
        assert!(
            String::from_utf8_lossy(&output.stdout).contains("this-is-a-comment"),
            "Comment was not decrypted"
        );
    }

    #[test]
    fn roundtrip_shamir() {
        // The .sops.yaml file ensures this file is encrypted with two key groups, each with one GPG key
        let file_path = prepare_temp_file("test_roundtrip_keygroups.yaml", "a: secret".as_bytes());
        let output = Command::new(SOPS_BINARY_PATH)
            .arg("encrypt")
            .arg("-i")
            .arg(file_path.clone())
            .output()
            .expect("Error running sops");
        assert!(
            output.status.success(),
            "SOPS failed to encrypt a file with Shamir Secret Sharing"
        );
        let output = Command::new(SOPS_BINARY_PATH)
            .arg("decrypt")
            .arg(file_path.clone())
            .output()
            .expect("Error running sops");
        assert!(
            output.status.success(),
            "SOPS failed to decrypt a file with Shamir Secret Sharing"
        );
        assert!(String::from_utf8_lossy(&output.stdout).contains("secret"));
    }

    #[test]
    fn roundtrip_shamir_missing_decryption_key() {
        // The .sops.yaml file ensures this file is encrypted with two key groups, each with one GPG key,
        // but we don't have one of the private keys
        let file_path = prepare_temp_file(
            "test_roundtrip_keygroups_missing_decryption_key.yaml",
            "a: secret".as_bytes(),
        );
        let output = Command::new(SOPS_BINARY_PATH)
            .arg("encrypt")
            .arg("-i")
            .arg(file_path.clone())
            .output()
            .expect("Error running sops");
        assert!(
            output.status.success(),
            "SOPS failed to encrypt a file with Shamir Secret Sharing"
        );
        let output = Command::new(SOPS_BINARY_PATH)
            .arg("decrypt")
            .arg(file_path.clone())
            .output()
            .expect("Error running sops");
        assert!(
            !output.status.success(),
            "SOPS succeeded decrypting a file with a missing decryption key"
        );
    }

    #[test]
    fn test_decrypt_file_multiple_keys() {
        let file_path = prepare_temp_file(
            "test_decrypt_file_multiple_keys.yaml",
            include_bytes!("../res/multiple_keys.yaml"),
        );
        let output = Command::new(SOPS_BINARY_PATH)
            .arg("decrypt")
            .arg(file_path.clone())
            .output()
            .expect("Error running sops");
        assert!(
            output.status.success(),
            "SOPS failed to decrypt a file that uses multiple keys"
        );
    }

    #[test]
    fn test_no_keygroups() {
        // The .sops.yaml file ensures this file is encrypted by zero keygroups
        let file_path = prepare_temp_file("test_no_keygroups.yaml", "a: secret".as_bytes());
        let output = Command::new(SOPS_BINARY_PATH)
            .arg("encrypt")
            .arg("-i")
            .arg(file_path.clone())
            .output()
            .expect("Error running sops");
        assert!(
            !output.status.success(),
            "SOPS succeeded encrypting a file without a key group"
        );
        assert_eq!(
            std::str::from_utf8(&output.stderr).unwrap(),
            "Could not generate data key: [empty key group provided]\n"
        );
    }

    #[test]
    fn test_zero_keygroups() {
        // The .sops.yaml file ensures this file is encrypted by zero keygroups
        let file_path = prepare_temp_file("test_zero_keygroups.yaml", "a: secret".as_bytes());
        let output = Command::new(SOPS_BINARY_PATH)
            .arg("encrypt")
            .arg("-i")
            .arg(file_path.clone())
            .output()
            .expect("Error running sops");
        assert!(
            !output.status.success(),
            "SOPS succeeded encrypting a file without a key group"
        );
        assert_eq!(
            std::str::from_utf8(&output.stderr).unwrap(),
            "Could not generate data key: [empty key group provided]\n"
        );
    }

    #[test]
    fn test_empty_keygroup() {
        // The .sops.yaml file ensures this file is encrypted by zero keygroups
        let file_path = prepare_temp_file("test_empty_keygroup.yaml", "a: secret".as_bytes());
        let output = Command::new(SOPS_BINARY_PATH)
            .arg("encrypt")
            .arg("-i")
            .arg(file_path.clone())
            .output()
            .expect("Error running sops");
        assert!(
            !output.status.success(),
            "SOPS succeeded encrypting a file without a key group"
        );
        assert_eq!(
            std::str::from_utf8(&output.stderr).unwrap(),
            "Could not generate data key: [empty key group provided]\n"
        );
    }

    #[test]
    fn extract_string() {
        let file_path = prepare_temp_file(
            "test_extract_string.yaml",
            "multiline: |\n  multi\n  line".as_bytes(),
        );
        let output = Command::new(SOPS_BINARY_PATH)
            .arg("encrypt")
            .arg("-i")
            .arg(file_path.clone())
            .output()
            .expect("Error running sops");
        assert!(output.status.success(), "SOPS failed to encrypt a file");
        let output = Command::new(SOPS_BINARY_PATH)
            .arg("decrypt")
            .arg("--extract")
            .arg("[\"multiline\"]")
            .arg(file_path.clone())
            .output()
            .expect("Error running sops");
        assert!(output.status.success(), "SOPS failed to extract");

        assert_eq!(output.stdout, b"multi\nline");
    }

    #[test]
    fn roundtrip_binary() {
        let data = b"\"\"{}this_is_binary_data";
        let file_path = prepare_temp_file("test.binary", data);
        let output = Command::new(SOPS_BINARY_PATH)
            .arg("encrypt")
            .arg("-i")
            .arg(file_path.clone())
            .output()
            .expect("Error running sops");
        assert!(
            output.status.success(),
            "SOPS failed to encrypt a binary file"
        );
        let output = Command::new(SOPS_BINARY_PATH)
            .arg("decrypt")
            .arg(file_path.clone())
            .output()
            .expect("Error running sops");
        assert!(
            output.status.success(),
            "SOPS failed to decrypt a binary file"
        );
        assert_eq!(output.stdout, data);
    }

    #[test]
    #[ignore]
    fn roundtrip_kms_encryption_context() {
        let kms_arn =
            env::var(KMS_KEY).expect("Expected $FUNCTIONAL_TEST_KMS_ARN env var to be set");

        let file_path = prepare_temp_file(
            "test_roundtrip_kms_encryption_context.json",
            b"{
    \"foo\": 2,
    \"bar\": \"baz\"
}",
        );

        let output = Command::new(SOPS_BINARY_PATH)
            .arg("encrypt")
            .arg("--kms")
            .arg(kms_arn)
            .arg("--encryption-context")
            .arg("foo:bar,one:two")
            .arg("-i")
            .arg(file_path.clone())
            .output()
            .expect("Error running sops");
        assert!(output.status.success(), "sops didn't exit successfully");

        let output = Command::new(SOPS_BINARY_PATH)
            .arg("decrypt")
            .arg(file_path.clone())
            .output()
            .expect("Error running sops");
        assert!(
            output.status.success(),
            "SOPS failed to decrypt a file with KMS Encryption Context"
        );
        assert!(String::from_utf8_lossy(&output.stdout).contains("foo"));
        assert!(String::from_utf8_lossy(&output.stdout).contains("baz"));
    }

    #[test]
    fn output_flag() {
        let input_path = prepare_temp_file("test_output_flag.binary", b"foo");
        let output_path = Path::join(TMP_DIR.path(), "output_flag.txt");
        let output = Command::new(SOPS_BINARY_PATH)
            .arg("encrypt")
            .arg("--output")
            .arg(&output_path)
            .arg(input_path.clone())
            .output()
            .expect("Error running sops");
        assert!(
            output.status.success(),
            "SOPS failed to decrypt a binary file"
        );
        assert_eq!(output.stdout, <&[u8]>::default());
        let mut f = File::open(&output_path).expect("output file not found");

        let mut contents = String::new();
        f.read_to_string(&mut contents)
            .expect("couldn't read output file contents");
        assert_ne!(contents, "", "Output file is empty");
    }

    #[test]
    fn key_commands_read_the_decryption_order() {
        let file_path = prepare_temp_file("test_decryption_order.yaml", b"foo: bar\n");
        assert!(
            Command::new(SOPS_BINARY_PATH)
                .arg("encrypt")
                .arg("-i")
                .arg(file_path.clone())
                .output()
                .expect("Error running sops")
                .status
                .success(),
            "SOPS failed to encrypt a file"
        );

        for args in [
            vec!["updatekeys", "--yes", &file_path],
            vec!["groups", "add", "--file", &file_path],
            vec!["groups", "delete", "--file", &file_path, "0"],
        ] {
            // A duplicate key type is an error, so this fails only if the order is read.
            let output = Command::new(SOPS_BINARY_PATH)
                .args(&args)
                .env("SOPS_DECRYPTION_ORDER", "age,age")
                .output()
                .expect("Error running sops");
            assert_eq!(
                output.status.code(),
                Some(112),
                "sops {:?}, stderr: {}",
                args,
                String::from_utf8_lossy(&output.stderr)
            );
        }
    }

    #[test]
    fn exec_env() {
        let file_path = prepare_temp_file(
            "test_exec_env.yaml",
            r#"foo: bar
bar: |-
  baz
  bam
"#
            .as_bytes(),
        );
        assert!(
            Command::new(SOPS_BINARY_PATH)
                .arg("encrypt")
                .arg("-i")
                .arg(file_path.clone())
                .output()
                .expect("Error running sops")
                .status
                .success(),
            "sops didn't exit successfully"
        );
        let print_foo = prepare_temp_file(
            "print_foo.sh",
            r#"#!/bin/bash
echo -E "${foo}"
"#
            .as_bytes(),
        );
        let output = Command::new(SOPS_BINARY_PATH)
            .arg("exec-env")
            .arg(file_path.clone())
            .arg(format!("/bin/bash {}", print_foo))
            .output()
            .expect("Error running sops");
        println!(
            "stdout: {}, stderr: {}",
            String::from_utf8_lossy(&output.stdout),
            String::from_utf8_lossy(&output.stderr)
        );
        assert!(output.status.success(), "sops didn't exit successfully");
        assert_eq!(String::from_utf8_lossy(&output.stdout), "bar\n");
        let print_bar = prepare_temp_file(
            "print_bar.sh",
            r#"#!/bin/bash
echo -E "${bar}"
"#
            .as_bytes(),
        );
        let output = Command::new(SOPS_BINARY_PATH)
            .arg("exec-env")
            .arg(file_path.clone())
            .arg(format!("/bin/bash {}", print_bar))
            .output()
            .expect("Error running sops");
        println!(
            "stdout: {}, stderr: {}",
            String::from_utf8_lossy(&output.stdout),
            String::from_utf8_lossy(&output.stderr)
        );
        assert!(output.status.success(), "sops didn't exit successfully");
        assert_eq!(String::from_utf8_lossy(&output.stdout), "baz\nbam\n");
    }

    #[test]
    fn exec_env_multiple_documents() {
        let file_path = prepare_temp_file(
            "test_exec_env_multiple_documents.yaml",
            b"foo: bar\n---\nbar: baz\n",
        );
        assert!(
            Command::new(SOPS_BINARY_PATH)
                .arg("encrypt")
                .arg("-i")
                .arg(file_path.clone())
                .output()
                .expect("Error running sops")
                .status
                .success(),
            "sops didn't exit successfully"
        );
        let output = Command::new(SOPS_BINARY_PATH)
            .arg("exec-env")
            .arg("--pristine")
            .arg(file_path.clone())
            .arg("echo \"foo=$foo bar=$bar\"")
            .output()
            .expect("Error running sops");
        println!(
            "stdout: {}, stderr: {}",
            String::from_utf8_lossy(&output.stdout),
            String::from_utf8_lossy(&output.stderr)
        );
        assert!(output.status.success(), "sops didn't exit successfully");
        assert_eq!(String::from_utf8_lossy(&output.stdout), "foo=bar bar=\n");
        assert!(String::from_utf8_lossy(&output.stderr)
            .contains("exec-env only uses the first of the 2 documents."));
    }

    #[test]
    fn exec_file() {
        let file_path = prepare_temp_file(
            "test_exec_file.yaml",
            r#"foo: bar
bar: |-
  baz
  bam
"#
            .as_bytes(),
        );
        assert!(
            Command::new(SOPS_BINARY_PATH)
                .arg("-e")
                .arg("-i")
                .arg(file_path.clone())
                .output()
                .expect("Error running sops")
                .status
                .success(),
            "sops didn't exit successfully"
        );
        let output = Command::new(SOPS_BINARY_PATH)
            .arg("exec-file")
            .arg("--output-type")
            .arg("json")
            .arg(file_path.clone())
            .arg("cat {}")
            .output()
            .expect("Error running sops");
        println!(
            "stdout: {}, stderr: {}",
            String::from_utf8_lossy(&output.stdout),
            String::from_utf8_lossy(&output.stderr)
        );
        assert!(output.status.success(), "sops didn't exit successfully");
        assert_eq!(
            String::from_utf8_lossy(&output.stdout),
            r#"{
	"foo": "bar",
	"bar": "baz\nbam"
}
"#
        );
    }

    #[test]
    fn exec_file_filename() {
        let file_path = prepare_temp_file(
            "test_exec_file_filename.yaml",
            r#"foo: bar
bar: |-
  baz
  bam
"#
            .as_bytes(),
        );
        assert!(
            Command::new(SOPS_BINARY_PATH)
                .arg("-e")
                .arg("-i")
                .arg(file_path.clone())
                .output()
                .expect("Error running sops")
                .status
                .success(),
            "sops didn't exit successfully"
        );
        let output = Command::new(SOPS_BINARY_PATH)
            .arg("exec-file")
            .arg("--no-fifo")
            .arg("--filename")
            .arg("foobar")
            .arg(file_path.clone())
            .arg("echo {}")
            .output()
            .expect("Error running sops");
        assert!(output.status.success(), "sops didn't exit successfully");
        println!(
            "stdout: {}, stderr: {}",
            String::from_utf8_lossy(&output.stdout),
            String::from_utf8_lossy(&output.stderr)
        );
        assert!(
            String::from_utf8_lossy(&output.stdout).ends_with("foobar\n"),
            "filename did not end with 'foobar'"
        );
    }

    #[test]
    fn decrypt_format() {
        // YAML
        let output = Command::new(SOPS_BINARY_PATH)
            .arg("decrypt")
            .arg("res/format.enc.yaml")
            .output()
            .expect("Error running sops");
        println!(
            "stdout: {}, stderr: {}",
            String::from_utf8_lossy(&output.stdout),
            String::from_utf8_lossy(&output.stderr)
        );
        assert!(output.status.success(), "SOPS didn't return successfully");
        assert!(
            String::from_utf8_lossy(&output.stdout) == "foo: bar\n",
            "Unexpected decrypted content"
        );

        // JSON
        let output = Command::new(SOPS_BINARY_PATH)
            .arg("decrypt")
            .arg("res/format.enc.json")
            .output()
            .expect("Error running sops");
        println!(
            "stdout: {}, stderr: {}",
            String::from_utf8_lossy(&output.stdout),
            String::from_utf8_lossy(&output.stderr)
        );
        assert!(output.status.success(), "SOPS didn't return successfully");
        assert!(
            String::from_utf8_lossy(&output.stdout) == "{\n\t\"foo\": \"bar\"\n}\n",
            "Unexpected decrypted content"
        );

        // DotEnv
        let output = Command::new(SOPS_BINARY_PATH)
            .arg("decrypt")
            .arg("res/format.enc.env")
            .output()
            .expect("Error running sops");
        println!(
            "stdout: {}, stderr: {}",
            String::from_utf8_lossy(&output.stdout),
            String::from_utf8_lossy(&output.stderr)
        );
        assert!(output.status.success(), "SOPS didn't return successfully");
        assert!(
            String::from_utf8_lossy(&output.stdout) == "foo = bar\n",
            "Unexpected decrypted content"
        );

        // INI
        let output = Command::new(SOPS_BINARY_PATH)
            .arg("decrypt")
            .arg("res/format.enc.ini")
            .output()
            .expect("Error running sops");
        println!(
            "stdout: {}, stderr: {}",
            String::from_utf8_lossy(&output.stdout),
            String::from_utf8_lossy(&output.stderr)
        );
        assert!(output.status.success(), "SOPS didn't return successfully");
        assert!(
            String::from_utf8_lossy(&output.stdout) == "[foo]\nbar = baz\n",
            "Unexpected decrypted content"
        );

        // INI (SOPS 3.13.0 / 3.13.1)
        let output = Command::new(SOPS_BINARY_PATH)
            .arg("decrypt")
            .arg("res/format-2.enc.ini")
            .output()
            .expect("Error running sops");
        println!(
            "stdout: {}, stderr: {}",
            String::from_utf8_lossy(&output.stdout),
            String::from_utf8_lossy(&output.stderr)
        );
        assert!(output.status.success(), "SOPS didn't return successfully");
        assert!(
            String::from_utf8_lossy(&output.stdout) == "[foo]\nbar = baz\n",
            "Unexpected decrypted content"
        );
    }

    #[test]
    fn proper_subcommands_warn_shadowed_global_flags() {
        let decrypt_flags: &[&[&str]] = &[
            &["--output-type", "json"],
            &["--input-type", "json"],
            &["--output", "ignored-output.json"],
            &["--extract", "[\"foo\"]"],
            &["--ignore-mac"],
        ];

        for flags in decrypt_flags {
            let output = Command::new(SOPS_BINARY_PATH)
                .args(*flags)
                .arg("decrypt")
                .arg("res/format.enc.yaml")
                .output()
                .expect("Error running sops");
            assert!(
                output.status.success(),
                "sops accepted global flags: {flags:?}"
            );
            assert!(
                String::from_utf8_lossy(&output.stderr)
                    .contains("is ignored when specified before the decrypt subcommand. Note that this will become an error in a future version."),
                "sops did not explain the ignored global flags: {flags:?}; stderr: {:?}",
                String::from_utf8_lossy(&output.stderr)
            );
        }

        for (subcommand, arguments) in [
            ("encrypt", vec!["nonexistent.yaml"]),
            ("rotate", vec!["nonexistent.yaml"]),
            // ("edit", vec!["nonexistent.yaml"]),  -- only enable this when we actively reject global flags
            ("set", vec!["nonexistent.yaml", "[\"foo\"]", "bar"]),
            ("unset", vec!["nonexistent.yaml", "[\"foo\"]"]),
        ] {
            let output = Command::new(SOPS_BINARY_PATH)
                .arg("--output-type")
                .arg("json")
                .arg(subcommand)
                .args(arguments)
                .output()
                .expect("Error running sops");
            assert!(
                String::from_utf8_lossy(&output.stderr).contains(&format!(
                    "is ignored when specified before the {subcommand} subcommand. Note that this will become an error in a future version."
                )),
                "sops did not explain the ignored --output-type global flag; stderr: {:?}",
                String::from_utf8_lossy(&output.stderr)
            );
        }
    }

    #[test]
    fn decrypt_output_type_after_subcommand_emits_json() {
        let output = Command::new(SOPS_BINARY_PATH)
            .arg("decrypt")
            .arg("--output-type")
            .arg("json")
            .arg("res/format.enc.yaml")
            .output()
            .expect("Error running sops");
        assert!(output.status.success(), "SOPS didn't return successfully");
        assert_eq!(
            String::from_utf8_lossy(&output.stdout),
            "{\n\t\"foo\": \"bar\"\n}\n",
            "Unexpected decrypted content"
        );
    }

    #[test]
    fn test_slice_comment_round_trip() {
        let file_path = prepare_temp_file(
            "test_slice_comment_round_trip.yaml",
            b"items:
  # sops:enc
  # trigger
  - real",
        );
        assert!(
            Command::new(SOPS_BINARY_PATH)
                .arg("encrypt")
                .arg("--encrypted-comment-regex")
                .arg("sops:enc")
                .arg("-i")
                .arg(file_path.clone())
                .output()
                .expect("Error running sops")
                .status
                .success(),
            "sops didn't exit successfully"
        );
        let output = Command::new(SOPS_BINARY_PATH)
            .arg("decrypt")
            .arg(file_path.clone())
            .output()
            .expect("Error running sops");
        println!(
            "stdout: {}, stderr: {}",
            String::from_utf8_lossy(&output.stdout),
            String::from_utf8_lossy(&output.stderr)
        );
        assert!(output.status.success(), "sops didn't exit successfully");
        let data = &String::from_utf8_lossy(&output.stdout);
        assert!(
            data == "items:
    # sops:enc
    # trigger
    - real
"
        );
    }

    #[test]
    fn test_no_clobber() {
        let input_path = prepare_temp_file("test_no_clobber.yaml", b"foo: bar");
        let output_path = Path::join(TMP_DIR.path(), "output_no_clobber.sops.yaml");
        let output = Command::new(SOPS_BINARY_PATH)
            .arg("encrypt")
            .arg("--no-clobber")
            .arg("--output")
            .arg(&output_path)
            .arg(input_path.clone())
            .output()
            .expect("Error running sops");
        assert!(
            output.status.success(),
            "SOPS failed to encrypt a YAML file with --no-clobber to a non-existing path"
        );
        assert_eq!(output.stdout, <&[u8]>::default());
        let mut f = File::open(&output_path).expect("output file not found");

        let mut contents = String::new();
        f.read_to_string(&mut contents)
            .expect("couldn't read output file contents");
        assert_ne!(contents, "", "Output file is empty");

        let output = Command::new(SOPS_BINARY_PATH)
            .arg("encrypt")
            .arg("--no-clobber")
            .arg("--output")
            .arg(&output_path)
            .arg(input_path.clone())
            .output()
            .expect("Error running sops");
        assert!(
            !output.status.success(),
            "SOPS failed to not encrypt a YAML file with --no-clobber to an existing path"
        );
        let stderr = String::from_utf8_lossy(&output.stderr);
        assert!(
            stderr.contains("Could not open output file for writing")
                && stderr.contains(": file exists"),
            "Comment was not encrypted; stderr: {:?}",
            stderr
        );
    }

    #[test]
    fn exec_env_input_type() {
        // The file extension does not tell that this is YAML
        let file_path = prepare_temp_file("test_exec_env_input_type.txt", b"foo: bar");
        assert!(
            Command::new(SOPS_BINARY_PATH)
                .arg("encrypt")
                .arg("-i")
                .arg("--input-type")
                .arg("yaml")
                .arg("--output-type")
                .arg("yaml")
                .arg(file_path.clone())
                .output()
                .expect("Error running sops")
                .status
                .success(),
            "sops didn't exit successfully"
        );
        let output = Command::new(SOPS_BINARY_PATH)
            .arg("exec-env")
            .arg("--input-type")
            .arg("yaml")
            .arg(file_path.clone())
            .arg("echo $foo")
            .output()
            .expect("Error running sops");
        println!(
            "stdout: {}, stderr: {}",
            String::from_utf8_lossy(&output.stdout),
            String::from_utf8_lossy(&output.stderr)
        );
        assert!(output.status.success(), "sops didn't exit successfully");
        assert_eq!(String::from_utf8_lossy(&output.stdout), "bar\n");
    }

    #[test]
    fn test_output_with_set_and_edit() {
        let file_path = prepare_temp_file("test_output_with_set_and_edit.yaml", b"foo: bar");
        let output_path = Path::join(TMP_DIR.path(), "output_set_and_edit.sops.yaml");
        assert!(
            Command::new(SOPS_BINARY_PATH)
                .arg("encrypt")
                .arg("-i")
                .arg(file_path.clone())
                .output()
                .expect("Error running sops")
                .status
                .success(),
            "SOPS failed to encrypt a file"
        );
        let before = std::fs::read(&file_path).expect("couldn't read input file");

        for args in [&["--set", r#"["foo"] "new""#][..], &[]] {
            let output = Command::new(SOPS_BINARY_PATH)
                .env("SOPS_EDITOR", "true")
                .args(args)
                .arg("--output")
                .arg(&output_path)
                .arg(file_path.clone())
                .output()
                .expect("Error running sops");
            let stderr = String::from_utf8_lossy(&output.stderr);
            assert!(
                !output.status.success() && stderr.contains("cannot use --output"),
                "SOPS did not reject --output with {:?}; stderr: {:?}",
                args,
                stderr
            );
            assert!(!output_path.exists(), "SOPS wrote the output file");
            let after = std::fs::read(&file_path).expect("couldn't read input file");
            assert_eq!(before, after, "SOPS modified the input file");
        }
    }

    fn umask(umask: u32) {
        #[cfg(target_family = "unix")]
        unsafe {
            libc::umask(umask as libc::mode_t);
        }
    }

    #[test]
    fn test_output_mode() {
        umask(0o022); // otherwise the tests don't really work
        let input_path = prepare_temp_file("test_output_mode.yaml", b"foo: bar");
        let output_path = Path::join(TMP_DIR.path(), "output_output_mode.sops.yaml");
        let output = Command::new(SOPS_BINARY_PATH)
            .arg("encrypt")
            .arg("--output-mode")
            .arg("default")
            .arg("--output")
            .arg(&output_path)
            .arg(input_path.clone())
            .output()
            .expect("Error running sops");
        assert!(
            output.status.success(),
            "SOPS failed to encrypt a YAML file"
        );
        assert_eq!(
            std::fs::metadata(&output_path)
                .expect("output file not found")
                .permissions()
                .mode()
                & 0o777,
            0o644,
            "Unexpected mode"
        );

        // Use --output-mode owner-create, but file is already there
        let output = Command::new(SOPS_BINARY_PATH)
            .arg("encrypt")
            .arg("--output-mode")
            .arg("owner-create")
            .arg("--output")
            .arg(&output_path)
            .arg(input_path.clone())
            .output()
            .expect("Error running sops");
        assert!(
            output.status.success(),
            "SOPS failed to encrypt a YAML file"
        );
        assert_eq!(
            std::fs::metadata(&output_path)
                .expect("output file not found")
                .permissions()
                .mode()
                & 0o777,
            0o644,
            "Unexpected mode"
        );

        // Remove output file
        std::fs::remove_file(&output_path).expect("Cannot remove output file");

        // Use --output-mode owner-create with file not being there
        let output = Command::new(SOPS_BINARY_PATH)
            .arg("encrypt")
            .arg("--output-mode")
            .arg("owner-create")
            .arg("--output")
            .arg(&output_path)
            .arg(input_path.clone())
            .output()
            .expect("Error running sops");
        assert!(
            output.status.success(),
            "SOPS failed to encrypt a YAML file"
        );
        assert_eq!(
            std::fs::metadata(&output_path)
                .expect("output file not found")
                .permissions()
                .mode()
                & 0o777,
            0o600,
            "Unexpected mode"
        );

        // Remove output file again
        std::fs::remove_file(&output_path).expect("Cannot remove output file");

        // Use --output-mode owner-always with file not being there
        let output = Command::new(SOPS_BINARY_PATH)
            .arg("encrypt")
            .arg("--output-mode")
            .arg("owner-always")
            .arg("--output")
            .arg(&output_path)
            .arg(input_path.clone())
            .output()
            .expect("Error running sops");
        assert!(
            output.status.success(),
            "SOPS failed to encrypt a YAML file"
        );
        assert_eq!(
            std::fs::metadata(&output_path)
                .expect("output file not found")
                .permissions()
                .mode()
                & 0o777,
            0o600,
            "Unexpected mode"
        );

        // Change permissions
        std::fs::set_permissions(&output_path, std::fs::Permissions::from_mode(0o644))
            .expect("Cannot change mode");

        // Use --output-mode owner-always with file being there
        let output = Command::new(SOPS_BINARY_PATH)
            .arg("encrypt")
            .arg("--output-mode")
            .arg("owner-always")
            .arg("--output")
            .arg(&output_path)
            .arg(input_path.clone())
            .output()
            .expect("Error running sops");
        assert!(
            output.status.success(),
            "SOPS failed to encrypt a YAML file"
        );
        assert_eq!(
            std::fs::metadata(&output_path)
                .expect("output file not found")
                .permissions()
                .mode()
                & 0o777,
            0o600,
            "Unexpected mode"
        );

        // Change permissions to read-only
        std::fs::set_permissions(&output_path, std::fs::Permissions::from_mode(0o400))
            .expect("Cannot change mode");

        // Use --output-mode owner-always with file being there, but not writable
        let output = Command::new(SOPS_BINARY_PATH)
            .arg("encrypt")
            .arg("--output-mode")
            .arg("owner-always")
            .arg("--output")
            .arg(&output_path)
            .arg(input_path.clone())
            .output()
            .expect("Error running sops");

        // Change permissions back before testing something so the file can easily be deleted
        std::fs::set_permissions(&output_path, std::fs::Permissions::from_mode(0o600))
            .expect("Cannot change mode");

        assert!(
            !output.status.success(),
            "SOPS succeeded to encrypt a YAML file to a read-only location"
        );
        let stderr = String::from_utf8_lossy(&output.stderr);
        assert!(
            stderr.contains("Could not open output file for writing")
                && stderr.contains(": permission denied"),
            "Comment was not encrypted; stderr: {:?}",
            stderr
        );
    }

    #[test]
    fn test_ini_emit_once() {
        let process = Command::new(SOPS_BINARY_PATH)
            .arg("encrypt")
            .arg("--filename-override")
            .arg("test.yaml")
            .arg("--output-type")
            .arg("ini")
            .stdin(Stdio::piped())
            .stdout(Stdio::piped())
            .spawn()
            .expect("Error running sops");
        write_to_stdin(
            &process,
            b"sec1:
  foo: bar
---
sec2:
  baz: bam
",
        );
        let output_enc = process.wait_with_output().expect("Failed to wait on sops");
        assert!(output_enc.status.success(), "sops didn't exit successfully");

        let process = Command::new(SOPS_BINARY_PATH)
            .arg("decrypt")
            .arg("--filename-override")
            .arg("test.ini")
            .arg("--output-type")
            .arg("ini")
            .stdin(Stdio::piped())
            .stdout(Stdio::piped())
            .spawn()
            .expect("Error running sops");
        write_to_stdin(&process, &output_enc.stdout);
        let output = process.wait_with_output().expect("Failed to wait on sops");
        assert!(output.status.success(), "sops didn't exit successfully");
        let dec_ini = &String::from_utf8_lossy(&output.stdout);
        assert_eq!(
            dec_ini,
            "[sec1]
foo = bar

[sec2]
baz = bam
"
        );
    }
}
