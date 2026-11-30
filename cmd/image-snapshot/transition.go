package main

import (
	"context"
	"flag"
	"fmt"
	"io"
	"os"
	"time"

	"github.com/splunk/splunk-ai-operator/internal/imagesnapshot"
	"github.com/splunk/splunk-ai-operator/internal/runtimetransition"
	appsv1 "k8s.io/api/apps/v1"
	"sigs.k8s.io/yaml"
)

const defaultMatrix = "config/agent-runtime/compatibility-matrix.yaml"

func cmdPreflightTransition(ctx context.Context, args []string, stdout, stderr io.Writer, newRegistry registryFactory) error {
	fs := flag.NewFlagSet("preflight-transition", flag.ContinueOnError)
	approval := fs.String("approval", "", "reviewed transition approval record")
	baseline := fs.String("baseline-candidate", "", "approved baseline candidate manifest")
	target := fs.String("target-candidate", "", "approved target candidate manifest")
	from := fs.String("from", "", "current AIPlatform export with resourceVersion")
	to := fs.String("to", "", "AIPlatform document with proposed feature values")
	operator := fs.String("operator", "", "operator Deployment with staged image mappings")
	currentOperator := fs.String("current-operator", "", "live Deployment export when checking a proposed target alias addition")
	matrix := fs.String("matrix", defaultMatrix, "candidate compatibility matrix")
	direction := fs.String("direction", "", "upgrade or rollback")
	report := fs.String("report", "", "write the successful compatibility decision as JSON")
	insecure := fs.Bool("insecure", false, "allow plain HTTP to registries")
	if err := parse(fs, args, stderr); err != nil {
		return err
	}
	if fs.NArg() != 0 || (*direction != runtimetransition.Upgrade && *direction != runtimetransition.Rollback) {
		return fmt.Errorf("preflight-transition requires --direction upgrade or rollback and named inputs")
	}

	in := runtimetransition.Inputs{Direction: *direction}
	type inputFile struct {
		flag, path string
		out        any
		checksum   *string
	}
	inputs := []inputFile{
		{"approval", *approval, &in.Approval, &in.ApprovalChecksum},
		{"baseline-candidate", *baseline, &in.Baseline.Manifest, &in.Baseline.Checksum},
		{"target-candidate", *target, &in.Target.Manifest, &in.Target.Checksum},
		{"matrix", *matrix, &in.Matrix, nil},
		{"from", *from, &in.From, nil},
		{"to", *to, &in.To, nil},
		{"operator", *operator, &in.Operator, nil},
	}
	if *currentOperator != "" {
		in.CurrentOperator = &appsv1.Deployment{}
		inputs = append(inputs, inputFile{"current-operator", *currentOperator, in.CurrentOperator, nil})
	}
	for _, input := range inputs {
		if input.path == "" {
			return fmt.Errorf("--%s is required", input.flag)
		}
		raw, err := os.ReadFile(input.path)
		if err != nil {
			return fmt.Errorf("cannot read --%s", input.flag)
		}
		decode := yaml.Unmarshal
		if input.flag == "approval" {
			decode = yaml.UnmarshalStrict
		}
		// A parser error may include document values. Keep those out of diagnostics.
		if err := decode(raw, input.out); err != nil {
			return fmt.Errorf("--%s does not contain a valid input document", input.flag)
		}
		if input.checksum != nil {
			*input.checksum = imagesnapshot.Checksum(raw)
		}
	}
	ctx, cancel := context.WithTimeout(ctx, 2*time.Minute)
	defer cancel()
	decision, patch, err := runtimetransition.Check(ctx, newRegistry(*insecure), in)
	if err != nil {
		return problem{err.Error()}
	}
	if *report != "" {
		f, err := os.OpenFile(*report, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
		if err != nil {
			return fmt.Errorf("cannot create the compatibility decision report")
		}
		writeErr := writeJSON(f, decision)
		closeErr := f.Close()
		if writeErr != nil || closeErr != nil {
			return fmt.Errorf("cannot write the compatibility decision report")
		}
	} else if err := writeJSON(stderr, decision); err != nil {
		return err
	}
	if len(patch) == 0 {
		return nil
	}
	_, err = fmt.Fprintln(stdout, string(patch))
	return err
}
